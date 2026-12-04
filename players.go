package main

import (
	"database/sql"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
)

const playerPageSize = 10

type playerRow struct {
	PlayerID int64    `json:"player_id"`
	Handle   string   `json:"handle"`
	Team     string   `json:"team"`
	Role     string   `json:"role"`
	Region   string   `json:"region"`
	ImageURL string   `json:"image_url"`
	KDA      *float64 `json:"kda"` // null when the player has no recorded games
}

type playerSearchResponse struct {
	Players    []playerRow `json:"players"`
	Regions    []string    `json:"regions"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	Total      int         `json:"total"`
	TotalPages int         `json:"total_pages"`
}

// PlayersSearchHandler handles GET /api/players.
// Query params: page, name, role (Top|Jungle|Mid|Bot|Support), team, region,
// min_kda, max_kda. When name is supplied, every other filter is ignored.
// KDA ratio = (kills + assists) / deaths over all recorded games. A player
// with kills/assists but zero deaths has KDA = kills + assists.
func PlayersSearchHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		q := r.URL.Query()

		page := 1
		if p := q.Get("page"); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid page")
				return
			}
			page = n
		}

		var (
			conds []string
			args  []any
		)

		if name := strings.TrimSpace(q.Get("name")); name != "" {
			conds = append(conds, `handle LIKE ? ESCAPE '\'`)
			args = append(args, "%"+escapeLike(name)+"%")
		} else {
			if role := q.Get("role"); role != "" {
				switch role {
				case "Top", "Jungle", "Mid", "Bot", "Support":
					conds = append(conds, "role = ?")
					args = append(args, role)
				default:
					writeError(w, http.StatusBadRequest, "invalid role")
					return
				}
			}
			if region := strings.TrimSpace(q.Get("region")); region != "" {
				conds = append(conds, "region = ?")
				args = append(args, region)
			}
			if team := strings.TrimSpace(q.Get("team")); team != "" {
				conds = append(conds, `pro_team LIKE ? ESCAPE '\'`)
				args = append(args, "%"+escapeLike(team)+"%")
			}

			var minKDA, maxKDA float64
			hasMin, hasMax := false, false
			for _, f := range []struct {
				key string
				val *float64
				has *bool
			}{{"min_kda", &minKDA, &hasMin}, {"max_kda", &maxKDA, &hasMax}} {
				s := strings.TrimSpace(q.Get(f.key))
				if s == "" {
					continue
				}
				v, err := strconv.ParseFloat(s, 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
					writeError(w, http.StatusBadRequest, "KDA values must be non-negative numbers")
					return
				}
				*f.val, *f.has = v, true
			}
			if hasMin && hasMax && minKDA > maxKDA {
				writeError(w, http.StatusBadRequest, "min KDA can't be greater than max KDA")
				return
			}
			if hasMin {
				conds = append(conds, "kda >= ?")
				args = append(args, minKDA)
			}
			if hasMax {
				conds = append(conds, "kda <= ?")
				args = append(args, maxKDA)
			}
		}

		where := ""
		if len(conds) > 0 {
			where = "WHERE " + strings.Join(conds, " AND ")
		}

		const base = `
			SELECT p.player_id AS player_id, p.handle AS handle, p.role AS role,
			       p.pro_team AS pro_team, p.region AS region,
			       COALESCE(p.image_url, '') AS image_url,
			       CASE WHEN COUNT(s.stat_id) = 0 THEN NULL
			            WHEN SUM(s.deaths) = 0 THEN 1.0 * SUM(s.kills + s.assists)
			            ELSE 1.0 * SUM(s.kills + s.assists) / SUM(s.deaths) END AS kda
			FROM pro_players p
			LEFT JOIN pro_match_stats s ON s.player_id = p.player_id
			GROUP BY p.player_id`

		var total int
		if err := db.QueryRow("SELECT COUNT(*) FROM ("+base+") "+where, args...).Scan(&total); err != nil {
			log.Printf("[PLAYERS ERROR] count failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load players")
			return
		}

		listArgs := append(append([]any{}, args...), playerPageSize, (page-1)*playerPageSize)
		rows, err := db.Query("SELECT player_id, handle, role, pro_team, region, image_url, kda FROM ("+base+") "+
			where+" ORDER BY kda DESC, handle COLLATE NOCASE LIMIT ? OFFSET ?", listArgs...)
		if err != nil {
			log.Printf("[PLAYERS ERROR] search failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load players")
			return
		}
		defer rows.Close()

		players := make([]playerRow, 0)
		for rows.Next() {
			var p playerRow
			var kda sql.NullFloat64
			if err := rows.Scan(&p.PlayerID, &p.Handle, &p.Role, &p.Team, &p.Region, &p.ImageURL, &kda); err != nil {
				log.Printf("[PLAYERS ERROR] scan failed: %v", err)
				writeError(w, http.StatusInternalServerError, "could not load players")
				return
			}
			if kda.Valid {
				v := math.Round(kda.Float64*100) / 100
				p.KDA = &v
			}
			players = append(players, p)
		}
		if err := rows.Err(); err != nil {
			log.Printf("[PLAYERS ERROR] row iteration failed: %v", err)
			writeError(w, http.StatusInternalServerError, "could not load players")
			return
		}

		regions := make([]string, 0)
		if rr, err := db.Query(`SELECT DISTINCT region FROM pro_players WHERE region != '' ORDER BY region`); err != nil {
			log.Printf("[PLAYERS ERROR] regions failed: %v", err)
		} else {
			defer rr.Close()
			for rr.Next() {
				var reg string
				if rr.Scan(&reg) == nil {
					regions = append(regions, reg)
				}
			}
		}

		writeJSON(w, http.StatusOK, playerSearchResponse{
			Players: players, Regions: regions, Page: page, PageSize: playerPageSize,
			Total: total, TotalPages: (total + playerPageSize - 1) / playerPageSize,
		})
	}
}
