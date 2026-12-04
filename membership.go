package main

// League membership: joining and leaving, plus the owner's kick and
// ownership-transfer actions (routed from LeagueItemHandler in leagues.go), and
// the check that removes incomplete teams when a league starts.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// kickMember handles DELETE /api/leagues/{id}/members/{userId} (owner only).
// The owner cannot be kicked; transfer ownership first.
func (h *LeaguesHandler) kickMember(w http.ResponseWriter, r *http.Request, id, userID int64) {
	d, ok := h.loadOwnedLeague(w, r, id)
	if !ok {
		return
	}
	if userID == d.OwnerID {
		writeError(w, http.StatusBadRequest, "the owner can't be kicked; transfer ownership first")
		return
	}
	tx, err := h.DB.Begin()
	if err == nil {
		defer tx.Rollback()
		if err = deleteTeamsTx(tx, id, userID); err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		log.Printf("[LEAGUES ERROR] kick failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not remove member")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

// transferLeague handles POST /api/leagues/{id}/transfer with {"user_id": N}.
// The new owner must already be a member of the league.
func (h *LeaguesHandler) transferLeague(w http.ResponseWriter, r *http.Request, id int64) {
	d, ok := h.loadOwnedLeague(w, r, id)
	if !ok {
		return
	}
	var req struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UserID < 1 {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.UserID == d.OwnerID {
		writeError(w, http.StatusBadRequest, "you already own this league")
		return
	}
	var n int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM fantasy_teams WHERE league_id = ? AND user_id = ?`,
		id, req.UserID).Scan(&n); err != nil {
		log.Printf("[LEAGUES ERROR] transfer lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not transfer league")
		return
	}
	if n == 0 {
		writeError(w, http.StatusBadRequest, "new owner must be a member of the league")
		return
	}
	if _, err := h.DB.Exec(`UPDATE leagues SET commissioner_id = ? WHERE league_id = ?`, req.UserID, id); err != nil {
		log.Printf("[LEAGUES ERROR] transfer failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not transfer league")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"league_id": id})
}

// ---------------------------------------------------------------------------
// Join / leave
// ---------------------------------------------------------------------------

// joinLeague handles POST /api/leagues/{id}/join with {"password": "..."}.
// Public leagues need no password. Fails if already joined or the league is full.
func (h *LeaguesHandler) joinLeague(w http.ResponseWriter, r *http.Request, id int64) {
	user := h.requireUser(w, r)
	if user == nil {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	// An empty body is fine for public leagues.
	_ = json.NewDecoder(r.Body).Decode(&req)

	tx, err := h.DB.Begin()
	if err != nil {
		log.Printf("[LEAGUES ERROR] begin failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not join league")
		return
	}
	defer tx.Rollback()

	var (
		maxTeams, teams, mine int
		hash                  sql.NullString
		started               bool
	)
	err = tx.QueryRow(`
		SELECT l.max_teams, l.password_hash,
		       (SELECT COUNT(*) FROM fantasy_teams t WHERE t.league_id = l.league_id),
		       (SELECT COUNT(*) FROM fantasy_teams t WHERE t.league_id = l.league_id AND t.user_id = ?)
		       ,COALESCE(l.start_date, '9999-12-31') <= date('now','localtime')
		FROM leagues l WHERE l.league_id = ?`, user.UserID, id,
	).Scan(&maxTeams, &hash, &teams, &mine, &started)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "league not found")
		return
	}
	if err != nil {
		log.Printf("[LEAGUES ERROR] join lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not join league")
		return
	}
	if mine > 0 {
		writeError(w, http.StatusConflict, "you are already in this league")
		return
	}
	if started {
		writeError(w, http.StatusConflict, "this league has already started and is closed to new players")
		return
	}
	if hash.Valid && hash.String != "" {
		if bcrypt.CompareHashAndPassword([]byte(hash.String), []byte(req.Password)) != nil {
			writeError(w, http.StatusForbidden, "incorrect league password")
			return
		}
	}
	if teams >= maxTeams {
		writeError(w, http.StatusConflict, "this league is full")
		return
	}

	if _, err := tx.Exec(
		`INSERT INTO fantasy_teams (league_id, user_id, team_name) VALUES (?, ?, ?)`,
		id, user.UserID, user.Username+"'s Team"); err != nil {
		log.Printf("[LEAGUES ERROR] join insert failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not join league")
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("[LEAGUES ERROR] join commit failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not join league")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "joined"})
}

// leaveLeague handles POST /api/leagues/{id}/leave.
// The owner can't leave; they must transfer ownership or delete the league.
func (h *LeaguesHandler) leaveLeague(w http.ResponseWriter, r *http.Request, id int64) {
	user := h.requireUser(w, r)
	if user == nil {
		return
	}

	var commissioner int64
	err := h.DB.QueryRow(`SELECT commissioner_id FROM leagues WHERE league_id = ?`, id).Scan(&commissioner)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "league not found")
		return
	}
	if err != nil {
		log.Printf("[LEAGUES ERROR] leave lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not leave league")
		return
	}
	if commissioner == user.UserID {
		writeError(w, http.StatusBadRequest, "the owner can't leave; transfer ownership or delete the league")
		return
	}

	tx, err := h.DB.Begin()
	if err == nil {
		defer tx.Rollback()
		if err = deleteTeamsTx(tx, id, user.UserID); err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		log.Printf("[LEAGUES ERROR] leave failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not leave league")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "left"})
}

// ---------------------------------------------------------------------------
// League start: remove incomplete teams
// ---------------------------------------------------------------------------

// startCheckInterval is how often the server looks for leagues that have just
// started. Start dates are whole days, so a minute is plenty.
const startCheckInterval = time.Minute

// runStartChecks enforces the league start rule now and then every
// startCheckInterval until the process exits. Run it in its own goroutine.
func runStartChecks(db *sql.DB) {
	for {
		if err := enforceStartedLeagues(db); err != nil {
			log.Printf("[LEAGUE START ERROR] %v", err)
		}
		time.Sleep(startCheckInterval)
	}
}

// enforceStartedLeagues processes every league whose start date has arrived
// and has not been checked yet (leagues.start_checked = 0). Each league is
// processed exactly once; see enforceLeagueStart.
func enforceStartedLeagues(db *sql.DB) error {
	rows, err := db.Query(`
		SELECT league_id FROM leagues
		WHERE start_checked = 0
		  AND start_date IS NOT NULL AND start_date <= date('now','localtime')`)
	if err != nil {
		return fmt.Errorf("find started leagues: %w", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("scan started league: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("find started leagues: %w", err)
	}
	for _, id := range ids {
		if err := enforceLeagueStart(db, id); err != nil {
			return fmt.Errorf("league %d: %w", id, err)
		}
	}
	return nil
}

// enforceLeagueStart applies the start rule to one league, in one transaction:
//   - every member whose team is missing a player in any of the six spots
//     (Top, Jungle, Mid, Bot, Support, Sub) is removed from the league;
//   - if the owner was removed, ownership goes to the most senior remaining
//     member (the one who joined first, i.e. the lowest team_id);
//   - if no members remain, the league is deleted.
//
// Otherwise the league is marked start_checked = 1 so it is never processed again.
func enforceLeagueStart(db *sql.DB, leagueID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var owner int64
	err = tx.QueryRow(`SELECT commissioner_id FROM leagues WHERE league_id = ? AND start_checked = 0`,
		leagueID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // deleted or already processed in the meantime
	}
	if err != nil {
		return err
	}

	rows, err := tx.Query(`
		SELECT DISTINCT t.user_id FROM fantasy_teams t
		WHERE t.league_id = ?
		  AND (SELECT COUNT(DISTINCT r.role) FROM roster_slots r
		       WHERE r.team_id = t.team_id
		         AND r.role IN ('Top', 'Jungle', 'Mid', 'Bot', 'Support', 'Sub')) < ?`,
		leagueID, len(teamSlots))
	if err != nil {
		return err
	}
	var kicked []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		kicked = append(kicked, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	ownerKicked := false
	for _, uid := range kicked {
		if err := deleteTeamsTx(tx, leagueID, uid); err != nil {
			return err
		}
		if uid == owner {
			ownerKicked = true
		}
	}

	// Most senior remaining member: the first to join (lowest team_id).
	var successor int64
	err = tx.QueryRow(`SELECT user_id FROM fantasy_teams WHERE league_id = ? ORDER BY team_id LIMIT 1`,
		leagueID).Scan(&successor)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.Exec(`DELETE FROM leagues WHERE league_id = ?`, leagueID); err != nil {
			return err
		}
		log.Printf("[LEAGUE START] league %d: removed %d incomplete team(s); no members left, league deleted",
			leagueID, len(kicked))
		return tx.Commit()
	case err != nil:
		return err
	}

	if ownerKicked {
		if _, err := tx.Exec(`UPDATE leagues SET commissioner_id = ? WHERE league_id = ?`,
			successor, leagueID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE leagues SET start_checked = 1 WHERE league_id = ?`, leagueID); err != nil {
		return err
	}
	if len(kicked) > 0 {
		msg := ""
		if ownerKicked {
			msg = fmt.Sprintf("; ownership passed to user %d", successor)
		}
		log.Printf("[LEAGUE START] league %d: removed %d incomplete team(s)%s", leagueID, len(kicked), msg)
	}
	return tx.Commit()
}
