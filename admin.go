package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	"fantasylol/playerimages"
)

type AdminHandler struct {
	DB *sql.DB
}

// TriggerLiveIngestion performs remote sync using Fandom bot credentials loaded from .env
func TriggerLiveIngestion(db *sql.DB) error {
	username := os.Getenv("FANDOM_USERNAME")
	botPass := os.Getenv("FANDOM_BOT_PASS")

	if username == "" || botPass == "" {
		return fmt.Errorf("FANDOM_USERNAME or FANDOM_BOT_PASS environment variable is missing")
	}

	bot, err := NewBotClient(leaguepediaAPI)
	if err != nil {
		return fmt.Errorf("failed to create bot client: %w", err)
	}

	if err := bot.Login(username, botPass); err != nil {
		log.Printf("[INGEST ERROR] Bot login failed: %v", err)
		return fmt.Errorf("fandom authentication failed: %w", err)
	}

	log.Println("[INGEST] Authenticated successfully.")

	// Read the last successful ingestion timestamp. All queries will be
	// filtered to only fetch games that occurred after this point.
	sinceDate, err := GetLastStatsUpdate(db)
	if err != nil {
		return fmt.Errorf("could not read last_stats_update: %w", err)
	}
	log.Printf("[INGEST] Incremental sync — fetching games after: %s", sinceDate)

	// Load game_ids already fully imported so we can skip them without
	// re-querying the API even within the current date window.
	knownGameIDs, err := loadKnownGameIDs(db)
	if err != nil {
		log.Printf("[INGEST WARNING] Could not load known game IDs: %v — proceeding without skip cache", err)
		knownGameIDs = make(map[string]struct{})
	}
	log.Printf("[INGEST] %d game_ids already fully imported", len(knownGameIDs))

	var regions = [...]string{"International", "North America", "Korea", "China", "EMEA"}
	allSucceeded := true

	for _, region := range regions {
		if err := IngestRecentLeagueStats(db, bot, region, sinceDate, knownGameIDs); err != nil {
			log.Printf("[INGEST WARNING] Region %s failed: %v", region, err)
			allSucceeded = false
		}
	}

	// Newly ingested players have no portrait yet. Fill them in now, reusing the
	// authenticated bot session. This is best-effort: a failure here is logged
	// but never fails the ingestion or blocks last_stats_update.
	fillMissingPlayerImages(db, bot)

	// Credit the newly ingested games to the teams that have the players active
	// right now. Done even after a partial failure so ingested games aren't missed.
	if err := awardTeamPoints(db); err != nil {
		log.Printf("[INGEST WARNING] Could not award team points: %v", err)
	}

	// Only advance the timestamp when every region completed without error.
	// A partial failure leaves last_stats_update unchanged so the next run
	// retries from the same point and nothing is silently skipped.
	if !allSucceeded {
		return fmt.Errorf("one or more regions failed; last_stats_update not advanced")
	}

	return SetLastStatsUpdate(db)
}

// StatsAPIHandler returns raw JSON of the ingested match stats
func StatsAPIHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		query := `
			SELECT DISTINCT
				p.player_id,
				p.handle,
				p.role,
				p.pro_team,
				p.region,
				COALESCE(p.image_url, '') AS image_url,
				COALESCE(s.match_date, '') AS match_date,
				COALESCE(s.win, 0) AS win,
				COALESCE(s.kills, 0) AS kills,
				COALESCE(s.deaths, 0) AS deaths,
				COALESCE(s.assists, 0) AS assists,
				COALESCE(s.creep_score, 0) AS creep_score,
				COALESCE(s.fantasy_points, 0.0) AS fantasy_points
			FROM pro_players p
			LEFT JOIN pro_match_stats s ON p.player_id = s.player_id
			ORDER BY s.match_date DESC, s.fantasy_points DESC;
		`

		rows, err := db.Query(query)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to retrieve stats: %v", err), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		type PlayerStatDTO struct {
			PlayerID      int     `json:"player_id"`
			Handle        string  `json:"handle"`
			Role          string  `json:"role"`
			ProTeam       string  `json:"pro_team"`
			Region        string  `json:"region"`
			ImageURL      string  `json:"image_url"`
			MatchDate     string  `json:"match_date"`
			Win           int     `json:"win"`
			Kills         int     `json:"kills"`
			Deaths        int     `json:"deaths"`
			Assists       int     `json:"assists"`
			CreepScore    int     `json:"creep_score"`
			FantasyPoints float64 `json:"fantasy_points"`
		}

		stats := make([]PlayerStatDTO, 0)
		for rows.Next() {
			var ps PlayerStatDTO

			err := rows.Scan(
				&ps.PlayerID,
				&ps.Handle,
				&ps.Role,
				&ps.ProTeam,
				&ps.Region,
				&ps.ImageURL,
				&ps.MatchDate,
				&ps.Win,
				&ps.Kills,
				&ps.Deaths,
				&ps.Assists,
				&ps.CreepScore,
				&ps.FantasyPoints,
			)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to scan row: %v", err), http.StatusInternalServerError)
				return
			}

			stats = append(stats, ps)
		}

		if err := rows.Err(); err != nil {
			http.Error(w, fmt.Sprintf("Error iterating rows: %v", err), http.StatusInternalServerError)
			return
		}

		json.NewEncoder(w).Encode(stats)
	}
}

// UpdatePlayerStatsHandler handles POST /admin/stats/update
func (h *AdminHandler) UpdatePlayerStatsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Received admin manual ingestion request...")

	if err := TriggerLiveIngestion(h.DB); err != nil {
		log.Printf("[ADMIN INGEST ERROR] %v", err)
		http.Error(w, fmt.Sprintf("Live ingestion failed: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"success","message":"Rosters and stats updated successfully"}`))
}

// ResetStatsDateHandler handles POST /admin/stats/reset-date
func (h *AdminHandler) ResetStatsDateHandler(w http.ResponseWriter, r *http.Request) {
	_, err := h.DB.Exec(`
		INSERT INTO system_settings (key, value, updated_at)
		VALUES ('last_stats_update', '2026-01-01 00:00:00', CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET
			value = '2026-01-01 00:00:00',
			updated_at = CURRENT_TIMESTAMP;
	`)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to reset stats date: %v", err), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"success","message":"Last stats update date reset to 2026-01-01"}`))
}

// fillMissingPlayerImages looks up a Leaguepedia portrait for every pro player
// that still has no image_url (typically players added by this ingestion run).
// Players that already have an image are skipped, so this is cheap when
// nothing is new. Errors are logged, never returned.
func fillMissingPlayerImages(db *sql.DB, bot *BotClient) {
	log.Println("[INGEST] Fetching images for players without one...")
	res, err := playerimages.FillMissing(db, &playerimages.Client{HTTP: bot.HTTPClient}, 0, false)
	if err != nil {
		log.Printf("[INGEST WARNING] Player image lookup failed: %v", err)
		return
	}
	log.Printf("[INGEST] Player images: %d updated, %d not found, %d failed (of %d missing)",
		res.Updated, res.NotFound, res.Failed, res.Total)
}

// localOnly restricts a handler to requests made from the server itself
// (ingest.sh, curl on the box). Behind nginx every request reaches Go from
// 127.0.0.1, so a request that carries proxy headers came from outside and is
// rejected too.
func localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		proxied := r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" || r.Header.Get("Forwarded") != ""
		if err != nil || ip == nil || !ip.IsLoopback() || proxied {
			http.Error(w, "forbidden: admin endpoints are only available from the server itself", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
