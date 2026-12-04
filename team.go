package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
)

// Team editing for a league: view the lineup, search pro players, and draft
// them into a position or the substitute spot. Only allowed before the league's
// start date, and a pro player can be on only one team per league.

// teamSlots is the left-to-right order of the editor. Role is the value stored
// in roster_slots.role (and pro_players.role for the five starters).
var teamSlots = []struct{ Role, Label string }{
	{"Top", "Top"},
	{"Jungle", "Jungle"},
	{"Mid", "Mid"},
	{"Bot", "ADC"},
	{"Support", "Support"},
	{"Sub", "Sub"},
}

// starterSlots is the five starting positions, in display order.
var starterSlots = teamSlots[:5]

// positionLabel is the display name for a pro_players.role value.
func positionLabel(role string) string {
	if role == "Bot" {
		return "ADC"
	}
	return role
}

type teamSlot struct {
	Slot     string `json:"slot"`  // Top, Jungle, Mid, Bot, Support or Sub
	Label    string `json:"label"` // text shown above the player
	PlayerID int64  `json:"player_id"`
	Handle   string `json:"handle"` // empty when nobody is drafted there
	ProTeam  string `json:"pro_team"`
	ImageURL string `json:"image_url"`
}

type teamView struct {
	LeagueID   int64      `json:"league_id"`
	LeagueName string     `json:"league_name"`
	TeamName   string     `json:"team_name"`
	Locked     bool       `json:"locked"` // league has started: lineup can no longer change
	Slots      []teamSlot `json:"slots"`
	Regions    []string   `json:"regions"`
}

type playerResult struct {
	PlayerID  int64  `json:"player_id"`
	Handle    string `json:"handle"`
	Position  string `json:"position"` // pro_players.role (Bot = ADC)
	Label     string `json:"position_label"`
	ProTeam   string `json:"pro_team"`
	Region    string `json:"region"`
	ImageURL  string `json:"image_url"`
	DraftedBy string `json:"drafted_by"` // username of another team in this league that has the player
	OnMyTeam  bool   `json:"on_my_team"`
	MySlot    string `json:"my_slot"` // slot the player holds on the current user's team (Top, ..., Sub), or ""
}

// userTeam is the current user's team in a league.
type userTeam struct {
	TeamID   int64
	TeamName string
	League   string
	Locked   bool
}

// requireTeam resolves the logged-in user's team in the league. It writes the
// error response and returns ok=false if the user is logged out, the league
// does not exist, or the user has no team in it.
func (h *LeaguesHandler) requireTeam(w http.ResponseWriter, r *http.Request, leagueID int64) (userTeam, bool) {
	var ut userTeam
	user := h.requireUser(w, r)
	if user == nil {
		return ut, false
	}

	var exists int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM leagues WHERE league_id = ?`, leagueID).Scan(&exists); err != nil {
		log.Printf("[TEAM ERROR] league lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load team")
		return ut, false
	}
	if exists == 0 {
		writeError(w, http.StatusNotFound, "league not found")
		return ut, false
	}

	err := h.DB.QueryRow(`
		SELECT t.team_id, t.team_name, l.name,
		       COALESCE(l.start_date, '9999-12-31') <= date('now','localtime')
		FROM fantasy_teams t JOIN leagues l ON l.league_id = t.league_id
		WHERE t.league_id = ? AND t.user_id = ?`, leagueID, user.UserID,
	).Scan(&ut.TeamID, &ut.TeamName, &ut.League, &ut.Locked)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusForbidden, "you don't have a team in this league")
		return ut, false
	}
	if err != nil {
		log.Printf("[TEAM ERROR] team lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load team")
		return ut, false
	}
	return ut, true
}

// loadTeamView builds the six-slot lineup and the region list for the editor.
func (h *LeaguesHandler) loadTeamView(leagueID int64, ut userTeam) (teamView, error) {
	view := teamView{
		LeagueID: leagueID, LeagueName: ut.League, TeamName: ut.TeamName, Locked: ut.Locked,
		Slots: make([]teamSlot, 0, len(teamSlots)), Regions: []string{},
	}

	rows, err := h.DB.Query(`
		SELECT r.role, p.player_id, p.handle, p.pro_team, COALESCE(p.image_url, '')
		FROM roster_slots r JOIN pro_players p ON p.player_id = r.player_id
		WHERE r.team_id = ?`, ut.TeamID)
	if err != nil {
		return view, err
	}
	byRole := map[string]teamSlot{}
	for rows.Next() {
		var role string
		var s teamSlot
		if err := rows.Scan(&role, &s.PlayerID, &s.Handle, &s.ProTeam, &s.ImageURL); err != nil {
			rows.Close()
			return view, err
		}
		byRole[role] = s
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return view, err
	}
	for _, pos := range teamSlots {
		s := byRole[pos.Role] // zero value when nobody is drafted there
		s.Slot, s.Label = pos.Role, pos.Label
		view.Slots = append(view.Slots, s)
	}

	reg, err := h.DB.Query(`SELECT DISTINCT region FROM pro_players WHERE region != '' ORDER BY region`)
	if err != nil {
		return view, err
	}
	defer reg.Close()
	for reg.Next() {
		var region string
		if err := reg.Scan(&region); err != nil {
			return view, err
		}
		view.Regions = append(view.Regions, region)
	}
	return view, reg.Err()
}

// getTeam handles GET /api/leagues/{id}/team.
func (h *LeaguesHandler) getTeam(w http.ResponseWriter, r *http.Request, leagueID int64) {
	ut, ok := h.requireTeam(w, r, leagueID)
	if !ok {
		return
	}
	view, err := h.loadTeamView(leagueID, ut)
	if err != nil {
		log.Printf("[TEAM ERROR] load view failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load team")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// searchPlayers handles GET /api/leagues/{id}/players.
// Query params: position (Top|Jungle|Mid|Bot|Support), region, name. A name
// overrides position and region. Results are not paginated and include who
// (if anyone) has already drafted each player in this league.
func (h *LeaguesHandler) searchPlayers(w http.ResponseWriter, r *http.Request, leagueID int64) {
	ut, ok := h.requireTeam(w, r, leagueID)
	if !ok {
		return
	}
	q := r.URL.Query()

	var (
		conds []string
		args  = []any{leagueID, ut.TeamID, ut.TeamID}
	)
	if name := strings.TrimSpace(q.Get("name")); name != "" {
		conds = append(conds, `p.handle LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(name)+"%")
	} else {
		if pos := q.Get("position"); pos != "" {
			valid := false
			for _, s := range starterSlots {
				if s.Role == pos {
					valid = true
				}
			}
			if !valid {
				writeError(w, http.StatusBadRequest, "invalid position")
				return
			}
			conds = append(conds, "p.role = ?")
			args = append(args, pos)
		}
		if region := q.Get("region"); region != "" {
			conds = append(conds, "p.region = ?")
			args = append(args, region)
		}
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	rows, err := h.DB.Query(`
		SELECT p.player_id, p.handle, p.role, p.pro_team, p.region, COALESCE(p.image_url, ''),
		       COALESCE((SELECT u.username
		                 FROM roster_slots r
		                 JOIN fantasy_teams t ON t.team_id = r.team_id
		                 JOIN users u ON u.user_id = t.user_id
		                 WHERE t.league_id = ? AND t.team_id != ? AND r.player_id = p.player_id
		                 ORDER BY u.username LIMIT 1), ''),
		       COALESCE((SELECT r.role FROM roster_slots r
		                 WHERE r.team_id = ? AND r.player_id = p.player_id LIMIT 1), '')
		FROM pro_players p
		`+where+`
		ORDER BY p.handle COLLATE NOCASE
		LIMIT 500`, args...)
	if err != nil {
		log.Printf("[TEAM ERROR] player search failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load players")
		return
	}
	defer rows.Close()

	players := make([]playerResult, 0)
	for rows.Next() {
		var p playerResult
		if err := rows.Scan(&p.PlayerID, &p.Handle, &p.Position, &p.ProTeam, &p.Region,
			&p.ImageURL, &p.DraftedBy, &p.MySlot); err != nil {
			log.Printf("[TEAM ERROR] player scan failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load players")
			return
		}
		p.Label = positionLabel(p.Position)
		p.OnMyTeam = p.MySlot != ""
		players = append(players, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("[TEAM ERROR] player rows failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load players")
		return
	}
	writeJSON(w, http.StatusOK, players)
}

// draftPlayer handles POST /api/leagues/{id}/team/draft with
// {"player_id": N, "slot": "Top|Jungle|Mid|Bot|Support|Sub"}.
// A starter slot only accepts a player of that position; Sub accepts anyone.
// Whoever was in the slot before is released. Fails if the league has started,
// the player is already in that spot, or another team in the league has them.
// A player already on this team is moved out of their current spot.
func (h *LeaguesHandler) draftPlayer(w http.ResponseWriter, r *http.Request, leagueID int64) {
	ut, ok := h.requireTeam(w, r, leagueID)
	if !ok {
		return
	}
	if ut.Locked {
		writeError(w, http.StatusConflict, "this league has started: teams can no longer be changed")
		return
	}

	var req struct {
		PlayerID int64  `json:"player_id"`
		Slot     string `json:"slot"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.PlayerID < 1 {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	validSlot := false
	for _, s := range teamSlots {
		if s.Role == req.Slot {
			validSlot = true
		}
	}
	if !validSlot {
		writeError(w, http.StatusBadRequest, "invalid slot")
		return
	}

	var role string
	err := h.DB.QueryRow(`SELECT role FROM pro_players WHERE player_id = ?`, req.PlayerID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "player not found")
		return
	}
	if err != nil {
		log.Printf("[TEAM ERROR] player lookup failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}
	if req.Slot != "Sub" && role != req.Slot {
		writeError(w, http.StatusBadRequest,
			"that player is a "+positionLabel(role)+" and can't be drafted as "+positionLabel(req.Slot))
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		log.Printf("[TEAM ERROR] begin failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}
	defer tx.Rollback()

	// A player already on this team can be moved between their starting position
	// and the sub spot. Drafting them into the spot they already hold is an error.
	var currentSlot string
	err = tx.QueryRow(`SELECT role FROM roster_slots WHERE team_id = ? AND player_id = ?`,
		ut.TeamID, req.PlayerID).Scan(&currentSlot)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("[TEAM ERROR] ownership check failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}
	if currentSlot == req.Slot {
		writeError(w, http.StatusConflict, "that player is already in that spot")
		return
	}
	if currentSlot != "" {
		// Take them out of their current spot; the insert below puts them in the new one.
		if _, err := tx.Exec(`DELETE FROM roster_slots WHERE team_id = ? AND player_id = ?`,
			ut.TeamID, req.PlayerID); err != nil {
			log.Printf("[TEAM ERROR] move failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not draft player")
			return
		}
	}

	// Free the slot first. This is a write, so it takes SQLite's write lock and
	// the availability check below cannot race with another draft.
	if _, err := tx.Exec(`DELETE FROM roster_slots WHERE team_id = ? AND role = ?`, ut.TeamID, req.Slot); err != nil {
		log.Printf("[TEAM ERROR] slot clear failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}
	res, err := tx.Exec(`
		INSERT INTO roster_slots (team_id, player_id, role, subbed_in_for)
		SELECT ?, ?, ?, NULL
		WHERE NOT EXISTS (
		    SELECT 1 FROM roster_slots r
		    JOIN fantasy_teams t ON t.team_id = r.team_id
		    WHERE t.league_id = ? AND r.player_id = ?)`,
		ut.TeamID, req.PlayerID, req.Slot, leagueID, req.PlayerID)
	if err != nil {
		log.Printf("[TEAM ERROR] draft insert failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "that player has already been drafted by another team in this league")
		return // deferred Rollback restores the slot we just cleared
	}
	// Any roster edit puts a subbed-in sub back on the bench.
	if _, err := tx.Exec(`UPDATE roster_slots SET subbed_in_for = NULL WHERE team_id = ? AND role = 'Sub'`, ut.TeamID); err != nil {
		log.Printf("[TEAM ERROR] sub reset failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("[TEAM ERROR] commit failed: %v", err)
		writeError(w, http.StatusInternalServerError, "could not draft player")
		return
	}

	view, err := h.loadTeamView(leagueID, ut)
	if err != nil {
		log.Printf("[TEAM ERROR] load view failed: %v", err)
		writeError(w, http.StatusInternalServerError, "player drafted, but the team could not be reloaded")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// teamRoute handles the /api/leagues/{id}/team and /players sub-routes.
// parts is the path after /api/leagues/, split on "/".
func (h *LeaguesHandler) teamRoute(w http.ResponseWriter, r *http.Request, id int64, parts []string) bool {
	switch {
	case len(parts) == 2 && parts[1] == "team" && r.Method == http.MethodGet:
		h.getTeam(w, r, id)
	case len(parts) == 2 && parts[1] == "players" && r.Method == http.MethodGet:
		h.searchPlayers(w, r, id)
	case len(parts) == 3 && parts[1] == "team" && parts[2] == "draft" && r.Method == http.MethodPost:
		h.draftPlayer(w, r, id)
	case len(parts) == 3 && parts[1] == "team" && parts[2] == "sub" && r.Method == http.MethodPost:
		h.swapSub(w, r, id)
	case len(parts) == 2 && parts[1] == "leaderboard" && r.Method == http.MethodGet:
		h.leaderboard(w, r, id)
	default:
		return false
	}
	return true
}
