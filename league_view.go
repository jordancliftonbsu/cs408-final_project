package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
)

// Individual league page: leaderboard, sub swap, sitewide top teams, and the
// per-game point crediting (awardTeamPoints) they all rely on.
//
//	GET  /api/leagues/{id}/leaderboard   standings, every team's six players, and the viewer's team
//	POST /api/leagues/{id}/team/sub      {"action":"in","slot":"Top"} or {"action":"out"}

// lineupPlayer is one of a team's six players as displayed: five position
// cards followed by the bench ("Sub") card.
type lineupPlayer struct {
	Slot     string `json:"slot"`  // Top, Jungle, Mid, Bot, Support, or Sub (bench card)
	Label    string `json:"label"` // text above the player
	Handle   string `json:"handle"`
	ProTeam  string `json:"pro_team"`
	ImageURL string `json:"image_url"`
	Active   bool   `json:"active"` // scoring points for the team right now
	IsSub    bool   `json:"is_sub"` // this card is the drafted sub (in a starter spot or on the bench)
}

type leaderboardEntry struct {
	Place    int            `json:"place"`
	UserID   int64          `json:"user_id"`
	Username string         `json:"username"`
	TeamName string         `json:"team_name"`
	Points   float64        `json:"points"`
	IsMe     bool           `json:"is_me"`
	SubbedIn string         `json:"subbed_in_for"` // position the sub currently fills, or ""
	Lineup   []lineupPlayer `json:"lineup"`
}

type leaderboardResponse struct {
	LeagueID    int64              `json:"league_id"`
	Name        string             `json:"name"`
	StartDate   string             `json:"start_date"`
	EndDate     string             `json:"end_date"`
	Started     bool               `json:"started"`
	Concluded   bool               `json:"concluded"`
	IsMember    bool               `json:"is_member"`
	CanEdit     bool               `json:"can_edit"` // member and league not started
	Leaderboard []leaderboardEntry `json:"leaderboard"`
}

// activeRosterSQL matches the roster_slots rows (alias r) that currently score:
// starters other than the one the sub replaced, plus the sub when subbed in.
const activeRosterSQL = `(
	(r.role != 'Sub' AND r.role != COALESCE(
		(SELECT s.subbed_in_for FROM roster_slots s WHERE s.team_id = r.team_id AND s.role = 'Sub'), ''))
	OR (r.role = 'Sub' AND r.subbed_in_for IS NOT NULL))`

// loadLineup builds a team's six displayed players. A sub that is subbed in
// takes the replaced starter's position and that starter moves to the bench
// card; otherwise the bench card holds the sub (inactive).
func (h *LeaguesHandler) loadLineup(teamID int64) ([]lineupPlayer, string, error) {
	rows, err := h.DB.Query(`
		SELECT r.role, COALESCE(r.subbed_in_for, ''), p.handle, p.pro_team, COALESCE(p.image_url, '')
		FROM roster_slots r JOIN pro_players p ON p.player_id = r.player_id
		WHERE r.team_id = ?`, teamID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	byRole := map[string]lineupPlayer{}
	var sub *lineupPlayer
	subFor := ""
	for rows.Next() {
		var role, replaces string
		var p lineupPlayer
		if err := rows.Scan(&role, &replaces, &p.Handle, &p.ProTeam, &p.ImageURL); err != nil {
			return nil, "", err
		}
		if role == "Sub" {
			p.IsSub = true
			sub, subFor = &p, replaces
			continue
		}
		byRole[role] = p
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	lineup := make([]lineupPlayer, 0, 6)
	bench := lineupPlayer{}
	if sub != nil {
		bench = *sub
	}
	for _, pos := range starterSlots {
		p := byRole[pos.Role]
		if sub != nil && subFor == pos.Role {
			bench = p // the starter goes to the bench card
			p = *sub
		}
		p.Slot, p.Label, p.Active = pos.Role, pos.Label, true
		lineup = append(lineup, p)
	}
	bench.Slot, bench.Label, bench.Active = "Sub", "Sub", false
	lineup = append(lineup, bench)
	return lineup, subFor, nil
}

// leaderboard handles GET /api/leagues/{id}/leaderboard. Points are the sums
// credited in team_stat_points (see awardTeamPoints). Any league can be viewed by anyone, members or not, logged in or not.
func (h *LeaguesHandler) leaderboard(w http.ResponseWriter, r *http.Request, leagueID int64) {
	var viewerID int64
	if u, err := h.Auth.userFromSession(r); err != nil {
		log.Printf("[LEAGUE VIEW ERROR] session lookup failed: %v", err)
	} else if u != nil {
		viewerID = u.UserID
	}

	resp := leaderboardResponse{LeagueID: leagueID, Leaderboard: []leaderboardEntry{}}
	err := h.DB.QueryRow(`
		SELECT name, COALESCE(start_date, ''), COALESCE(end_date, ''),
		       COALESCE(start_date, '9999-12-31') <= date('now','localtime'),
		       COALESCE(end_date, '9999-12-31') < date('now','localtime'),
		       EXISTS(SELECT 1 FROM fantasy_teams t WHERE t.league_id = leagues.league_id AND t.user_id = ?)
		FROM leagues WHERE league_id = ?`, viewerID, leagueID,
	).Scan(&resp.Name, &resp.StartDate, &resp.EndDate,
		&resp.Started, &resp.Concluded, &resp.IsMember)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "league not found")
		return
	}
	if err != nil {
		log.Printf("[LEAGUE VIEW ERROR] league lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load league")
		return
	}
	resp.CanEdit = resp.IsMember && !resp.Started

	rows, err := h.DB.Query(`
		SELECT t.team_id, t.user_id, u.username, t.team_name,
		       COALESCE((SELECT SUM(p.points) FROM team_stat_points p WHERE p.team_id = t.team_id), 0.0) AS pts
		FROM fantasy_teams t
		JOIN users u ON u.user_id = t.user_id
		WHERE t.league_id = ?
		ORDER BY pts DESC, t.team_id ASC`, leagueID)
	if err != nil {
		log.Printf("[LEAGUE VIEW ERROR] standings query failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load league")
		return
	}
	teamIDs := []int64{}
	for rows.Next() {
		var e leaderboardEntry
		var teamID int64
		if err := rows.Scan(&teamID, &e.UserID, &e.Username, &e.TeamName, &e.Points); err != nil {
			rows.Close()
			log.Printf("[LEAGUE VIEW ERROR] standings scan failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load league")
			return
		}
		e.IsMe = viewerID != 0 && e.UserID == viewerID
		resp.Leaderboard = append(resp.Leaderboard, e)
		teamIDs = append(teamIDs, teamID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Printf("[LEAGUE VIEW ERROR] standings rows failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load league")
		return
	}

	for i := range resp.Leaderboard {
		e := &resp.Leaderboard[i]
		// Tied teams share a place.
		if i > 0 && e.Points == resp.Leaderboard[i-1].Points {
			e.Place = resp.Leaderboard[i-1].Place
		} else {
			e.Place = i + 1
		}
		e.Lineup, e.SubbedIn, err = h.loadLineup(teamIDs[i])
		if err != nil {
			log.Printf("[LEAGUE VIEW ERROR] lineup failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load league")
			return
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// swapSub handles POST /api/leagues/{id}/team/sub.
// {"action":"in","slot":"Top"}: the sub replaces the starter in that position.
// {"action":"out"}: the sub goes back to the bench and the starter returns.
func (h *LeaguesHandler) swapSub(w http.ResponseWriter, r *http.Request, leagueID int64) {
	ut, ok := h.requireTeam(w, r, leagueID)
	if !ok {
		return
	}
	var req struct {
		Action string `json:"action"`
		Slot   string `json:"slot"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var concluded bool
	if err := h.DB.QueryRow(`SELECT COALESCE(end_date, '9999-12-31') < date('now','localtime')
		FROM leagues WHERE league_id = ?`, leagueID).Scan(&concluded); err != nil {
		log.Printf("[LEAGUE VIEW ERROR] league lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not swap players")
		return
	}
	if concluded {
		writeError(w, http.StatusConflict, "this league has concluded: substitutions are closed")
		return
	}

	var res sql.Result
	var err error
	switch req.Action {
	case "in":
		valid := false
		for _, pos := range starterSlots {
			if pos.Role == req.Slot {
				valid = true
			}
		}
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid position")
			return
		}
		res, err = h.DB.Exec(`
			UPDATE roster_slots SET subbed_in_for = ?
			WHERE team_id = ? AND role = 'Sub' AND subbed_in_for IS NULL
			  AND EXISTS (SELECT 1 FROM roster_slots s WHERE s.team_id = ? AND s.role = ?)`,
			req.Slot, ut.TeamID, ut.TeamID, req.Slot)
	case "out":
		res, err = h.DB.Exec(`
			UPDATE roster_slots SET subbed_in_for = NULL
			WHERE team_id = ? AND role = 'Sub' AND subbed_in_for IS NOT NULL`, ut.TeamID)
	default:
		writeError(w, http.StatusBadRequest, "action must be in or out")
		return
	}
	if err != nil {
		log.Printf("[LEAGUE VIEW ERROR] swap failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not swap players")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if req.Action == "in" {
			writeError(w, http.StatusConflict, "can't swap: you need a sub on the bench and a player in that position")
		} else {
			writeError(w, http.StatusConflict, "your sub is not currently subbed in")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type sitewideEntry struct {
	Place    int     `json:"place"`
	Username string  `json:"username"`
	TeamName string  `json:"team_name"`
	LeagueID int64   `json:"league_id"`
	League   string  `json:"league_name"`
	Points   float64 `json:"points"`
}

// SitewideLeaderboardHandler handles GET /api/leaderboard: the five
// highest-scoring fantasy teams across all public leagues. Private leagues
// are left out so their members aren't exposed.
func SitewideLeaderboardHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		rows, err := db.Query(`
			SELECT u.username, t.team_name, l.league_id, l.name,
			       COALESCE((SELECT SUM(p.points) FROM team_stat_points p WHERE p.team_id = t.team_id), 0.0) AS pts
			FROM fantasy_teams t
			JOIN users u ON u.user_id = t.user_id
			JOIN leagues l ON l.league_id = t.league_id
			WHERE l.password_hash IS NULL OR l.password_hash = ''
			ORDER BY pts DESC, t.team_id ASC
			LIMIT 5`)
		if err != nil {
			log.Printf("[LEADERBOARD ERROR] query failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load leaderboard")
			return
		}
		defer rows.Close()

		entries := make([]sitewideEntry, 0, 5)
		for rows.Next() {
			var e sitewideEntry
			if err := rows.Scan(&e.Username, &e.TeamName, &e.LeagueID, &e.League, &e.Points); err != nil {
				log.Printf("[LEADERBOARD ERROR] scan failed: %v", err)
				writeError(w, http.StatusInternalServerError, "could not load leaderboard")
				return
			}
			e.Place = len(entries) + 1
			entries = append(entries, e)
		}
		if err := rows.Err(); err != nil {
			log.Printf("[LEADERBOARD ERROR] rows failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load leaderboard")
			return
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

// awardTeamPoints credits every newly ingested game (points_awarded = 0) to
// the fantasy teams that have the player active right now, then marks the game
// as processed so it is never credited again. A game only counts for a league
// if it was played between the league's start and end dates (inclusive), so
// games before the start give nothing. Because the credit is stored in
// team_stat_points at this moment, later sub swaps never change past points.
//
// Run it after every ingestion, and at startup to credit any rows that were
// inserted while the server was not running.
func awardTeamPoints(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO team_stat_points (team_id, stat_id, points)
		SELECT t.team_id, m.stat_id, m.fantasy_points
		FROM pro_match_stats m
		JOIN roster_slots r ON r.player_id = m.player_id AND ` + activeRosterSQL + `
		JOIN fantasy_teams t ON t.team_id = r.team_id
		JOIN leagues l ON l.league_id = t.league_id
		WHERE m.points_awarded = 0
		  AND l.start_date IS NOT NULL
		  AND date(m.match_date) >= l.start_date
		  AND (l.end_date IS NULL OR date(m.match_date) <= l.end_date)`); err != nil {
		return fmt.Errorf("award points: %w", err)
	}
	if _, err := tx.Exec(`UPDATE pro_match_stats SET points_awarded = 1 WHERE points_awarded = 0`); err != nil {
		return fmt.Errorf("mark stats awarded: %w", err)
	}
	if _, err := tx.Exec(`
		UPDATE fantasy_teams SET total_points =
			COALESCE((SELECT SUM(p.points) FROM team_stat_points p WHERE p.team_id = fantasy_teams.team_id), 0.0)`); err != nil {
		return fmt.Errorf("update team totals: %w", err)
	}
	return tx.Commit()
}
