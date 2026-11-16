// Package playerimages looks up pro player portraits on Leaguepedia and fills
// pro_players.image_url with them. It is shared by the live ingestion
// (TriggerLiveIngestion) and the standalone cmd/fetch-player-images tool.
package playerimages

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// APIURL is the Leaguepedia (Fandom) MediaWiki API endpoint.
	APIURL = "https://lol.fandom.com/api.php"
	// UserAgent identifies this application to Fandom.
	UserAgent = "FantasyLoLBot/1.0 (+https://fantasylol.com; admin@fantasylol.com) Go-HTTP-Client/1.1"

	// queryDelay is the pause before every API call to respect rate limits.
	queryDelay = 2 * time.Second
	// thumbWidth is the width in px of the thumbnail stored in image_url.
	thumbWidth = 160
)

// Client talks to the Leaguepedia API. Pass an already-authenticated
// *http.Client (with a cookie jar) to reuse a bot session, or any client for
// anonymous access.
type Client struct {
	HTTP *http.Client
}

// get performs a GET against the wiki API and decodes the JSON response into
// out, retrying on network errors, rate limiting and transient API errors.
func (c *Client) get(params url.Values, out any) error {
	const maxAttempts = 4
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		time.Sleep(queryDelay)

		req, err := http.NewRequest(http.MethodGet, APIURL+"?"+params.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", UserAgent)

		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			log.Printf("[PLAYER IMAGES] network error, attempt %d/%d: %v", attempt, maxAttempts, err)
			time.Sleep(5 * time.Second)
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			time.Sleep(5 * time.Second)
			continue
		}

		var apiErr struct {
			Error *struct {
				Code string `json:"code"`
				Info string `json:"info"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &apiErr); err != nil {
			lastErr = fmt.Errorf("invalid JSON (HTTP %d): %w", resp.StatusCode, err)
			time.Sleep(5 * time.Second)
			continue
		}
		if apiErr.Error != nil {
			lastErr = fmt.Errorf("API error %s: %s", apiErr.Error.Code, apiErr.Error.Info)
			if strings.Contains(apiErr.Error.Code, "ratelimited") {
				log.Printf("[PLAYER IMAGES] rate limited, pausing 65s (attempt %d/%d)", attempt, maxAttempts)
				time.Sleep(65 * time.Second)
			} else {
				time.Sleep(5 * time.Second)
			}
			continue
		}
		return json.Unmarshal(body, out)
	}
	return lastErr
}

// Login authenticates the client's session as a bot account.
func (c *Client) Login(username, botPassword string) error {
	var tok struct {
		Query struct {
			Tokens struct {
				LoginToken string `json:"logintoken"`
			} `json:"tokens"`
		} `json:"query"`
	}
	if err := c.get(url.Values{
		"action": {"query"}, "meta": {"tokens"}, "type": {"login"}, "format": {"json"},
	}, &tok); err != nil {
		return err
	}

	form := url.Values{
		"action": {"login"}, "lgname": {username}, "lgpassword": {botPassword},
		"lgtoken": {tok.Query.Tokens.LoginToken}, "format": {"json"},
	}
	req, err := http.NewRequest(http.MethodPost, APIURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var res struct {
		Login struct {
			Result string `json:"result"`
			Reason string `json:"reason"`
		} `json:"login"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return err
	}
	if res.Login.Result != "Success" {
		return fmt.Errorf("%s %s", res.Login.Result, res.Login.Reason)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Picking the best image
// ---------------------------------------------------------------------------

type image struct {
	FileName       string
	ImageType      string
	IsProfileImage bool
}

var (
	yearRe  = regexp.MustCompile(`\b(20\d{2})\b`)
	splitRe = regexp.MustCompile(`(?i)\b(?:split|season|stage)\s*(\d)\b`)
)

// recency estimates how recent an image is from its file name (most Leaguepedia
// player images look like "TL Yeon 2026 Split 1.png"). Larger is newer.
func recency(name string) int {
	year, split := 0, 0
	if m := yearRe.FindStringSubmatch(name); m != nil {
		year, _ = strconv.Atoi(m[1])
	}
	if m := splitRe.FindStringSubmatch(name); m != nil {
		split, _ = strconv.Atoi(m[1])
	}
	return year*10 + split
}

// pickBest returns the file name of the most suitable avatar: a profile
// headshot, newest year/split first. Full-body shots are used only when nothing
// else exists. Returns "" when there are no candidates.
func pickBest(images []image) string {
	best, bestScore := "", -1
	for _, img := range images {
		if strings.TrimSpace(img.FileName) == "" {
			continue
		}
		sc := recency(img.FileName)
		if strings.EqualFold(img.ImageType, "Headshot") {
			sc += 2000000
		}
		if img.IsProfileImage {
			sc += 1000000
		}
		if strings.Contains(strings.ToLower(img.ImageType), "body") {
			sc -= 500000
		}
		if sc > bestScore {
			best, bestScore = img.FileName, sc
		}
	}
	return best
}

// ---------------------------------------------------------------------------
// Wiki lookups
// ---------------------------------------------------------------------------

func (c *Client) fetchImages(pageName string) ([]image, error) {
	if strings.Contains(pageName, `"`) {
		return nil, fmt.Errorf("page name contains a double quote")
	}
	var resp struct {
		CargoQuery []struct {
			Title map[string]string `json:"title"`
		} `json:"cargoquery"`
	}
	err := c.get(url.Values{
		"action": {"cargoquery"}, "format": {"json"},
		"tables": {"PlayerImages"},
		"fields": {"FileName,ImageType,IsProfileImage"},
		"where":  {`Link="` + pageName + `"`},
		"limit":  {"200"},
	}, &resp)
	if err != nil {
		return nil, err
	}
	images := make([]image, 0, len(resp.CargoQuery))
	for _, row := range resp.CargoQuery {
		images = append(images, image{
			FileName:       row.Title["FileName"],
			ImageType:      row.Title["ImageType"],
			IsProfileImage: row.Title["IsProfileImage"] == "1",
		})
	}
	return images, nil
}

func (c *Client) resolveURL(fileName string) (string, error) {
	var resp struct {
		Query struct {
			Pages map[string]struct {
				Missing   *struct{} `json:"missing"`
				ImageInfo []struct {
					ThumbURL string `json:"thumburl"`
					URL      string `json:"url"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	err := c.get(url.Values{
		"action": {"query"}, "format": {"json"},
		"titles":     {"File:" + fileName},
		"prop":       {"imageinfo"},
		"iiprop":     {"url"},
		"iiurlwidth": {strconv.Itoa(thumbWidth)},
	}, &resp)
	if err != nil {
		return "", err
	}
	for _, page := range resp.Query.Pages {
		if page.Missing != nil || len(page.ImageInfo) == 0 {
			continue
		}
		if t := page.ImageInfo[0].ThumbURL; t != "" {
			return t, nil
		}
		return page.ImageInfo[0].URL, nil
	}
	return "", fmt.Errorf("file %q not found on the wiki", fileName)
}

// FindImageURL returns the best avatar URL for a Leaguepedia player page, or
// "" (with a nil error) when the wiki lists no image for that player.
func (c *Client) FindImageURL(pageName string) (string, error) {
	images, err := c.fetchImages(pageName)
	if err != nil {
		return "", err
	}
	file := pickBest(images)
	if file == "" {
		return "", nil
	}
	return c.resolveURL(file)
}

// ---------------------------------------------------------------------------
// Database
// ---------------------------------------------------------------------------

// Result summarizes a FillMissing run.
type Result struct {
	Total, Updated, NotFound, Failed int
}

// FillMissing looks up and stores an image for every pro player whose
// image_url is empty. Players that already have one are never touched, so it is
// cheap to call after every ingestion. limit > 0 caps how many are processed;
// dryRun looks images up without writing them. Per-player failures are logged
// and counted, not returned.
func FillMissing(db *sql.DB, c *Client, limit int, dryRun bool) (Result, error) {
	var res Result

	rows, err := db.Query(`
		SELECT player_id, handle, COALESCE(NULLIF(leaguepedia_id, ''), handle)
		FROM pro_players
		WHERE image_url IS NULL OR TRIM(image_url) = ''
		ORDER BY player_id`)
	if err != nil {
		return res, fmt.Errorf("query players: %w", err)
	}
	type player struct {
		id           int64
		handle, page string
	}
	var players []player
	for rows.Next() {
		var p player
		if err := rows.Scan(&p.id, &p.handle, &p.page); err != nil {
			rows.Close()
			return res, err
		}
		players = append(players, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	if limit > 0 && len(players) > limit {
		players = players[:limit]
	}
	res.Total = len(players)

	for i, p := range players {
		prefix := fmt.Sprintf("[PLAYER IMAGES] [%d/%d] %s", i+1, len(players), p.handle)

		imgURL, err := c.FindImageURL(p.page)
		if err != nil {
			log.Printf("%s: lookup failed: %v", prefix, err)
			res.Failed++
			continue
		}
		if imgURL == "" {
			log.Printf("%s: no images listed for %q", prefix, p.page)
			res.NotFound++
			continue
		}
		if !dryRun {
			if _, err := db.Exec(
				`UPDATE pro_players SET image_url = ?
				 WHERE player_id = ? AND (image_url IS NULL OR TRIM(image_url) = '')`,
				imgURL, p.id); err != nil {
				log.Printf("%s: database update failed: %v", prefix, err)
				res.Failed++
				continue
			}
		}
		log.Printf("%s: %s", prefix, imgURL)
		res.Updated++
	}
	return res, nil
}
