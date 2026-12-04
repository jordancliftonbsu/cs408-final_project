package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

// InitDB handles the SQLite connection and schema setup, then automatically
// seeds the database from seed.sql on every startup. Because all seed
// statements use INSERT OR IGNORE, running against an already-populated
// database is safe — existing rows are never overwritten.
func InitDB() (*sql.DB, error) {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./data/fantasylol.db"
	}

	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Apply schema (all CREATE TABLE IF NOT EXISTS — safe to re-run)
	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		return nil, fmt.Errorf("failed to read schema.sql: %w", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		return nil, fmt.Errorf("failed to execute schema.sql: %w", err)
	}

	// Migrate databases created before columns that were added later (see columnMigrations)
	// (CREATE TABLE IF NOT EXISTS does not add columns to existing tables).
	if err := ensureColumns(db); err != nil {
		return nil, fmt.Errorf("failed to migrate schema: %w", err)
	}

	// Seed demo data (INSERT OR IGNORE — safe to re-run, never overwrites)
	SeedData(db)

	// Credit any stats inserted while the server was down (and backfill games
	// that predate point tracking).
	if err := awardTeamPoints(db); err != nil {
		return nil, fmt.Errorf("failed to award team points: %w", err)
	}

	return db, nil
}

// SeedData reads seed.sql and executes its contents against the database.
// Existing records (matching handles) are skipped automatically via INSERT OR IGNORE.
func SeedData(db *sql.DB) {
	log.Println("[SEED DATA] Reading seed.sql file...")

	sqlContent, err := os.ReadFile("seed.sql")
	if err != nil {
		log.Printf("[SEED DATA ERROR] Failed to read seed.sql file: %v", err)
		return
	}

	log.Println("[SEED DATA] Seeding database with SQL statements...")

	_, err = db.Exec(string(sqlContent))
	if err != nil {
		log.Printf("[SEED DATA ERROR] Failed to execute seed SQL statements: %v", err)
		return
	}

	log.Println("[SEED DATA] Successfully seeded database from seed.sql!")
}

// setupRoutes registers all application endpoints on a new ServeMux
func setupRoutes(db *sql.DB) *http.ServeMux {
	mux := http.NewServeMux()

	adminHandler := &AdminHandler{DB: db}
	authHandler := &AuthHandler{DB: db}

	mux.HandleFunc("/api/stats", StatsAPIHandler(db))
	mux.HandleFunc("/api/players", PlayersSearchHandler(db))
	mux.HandleFunc("/api/leaderboard", SitewideLeaderboardHandler(db))

	// Authentication Endpoints
	mux.HandleFunc("/api/auth/register", authHandler.RegisterHandler)
	mux.HandleFunc("/api/auth/login", authHandler.LoginHandler)
	mux.HandleFunc("/api/auth/logout", authHandler.LogoutHandler)
	mux.HandleFunc("/api/auth/me", authHandler.MeHandler)

	// League Endpoints
	leaguesHandler := &LeaguesHandler{DB: db, Auth: authHandler}
	mux.HandleFunc("/api/leagues/mine", leaguesHandler.MyLeaguesHandler)
	mux.HandleFunc("/api/leagues/mine/active", leaguesHandler.ActiveLeaguesHandler)
	mux.HandleFunc("/api/leagues", leaguesHandler.LeaguesCollectionHandler) // GET search, POST create
	mux.HandleFunc("/api/leagues/", leaguesHandler.LeagueItemHandler)       // GET/PUT /api/leagues/{id}

	// Health & Utility Endpoints
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	mux.HandleFunc("/api/hello", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Hello World from FantasyLoL Backend!")
	})

	// Admin Endpoints
	mux.HandleFunc("/admin/stats/update", localOnly(adminHandler.UpdatePlayerStatsHandler))
	mux.HandleFunc("/admin/stats/reset-date", localOnly(adminHandler.ResetStatsDateHandler))

	// Page Routes: clean URLs for the static pages in ./public. Exact-match
	// patterns take precedence over the "/" static file server below.
	servePage := func(file string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, "./public/"+file)
		}
	}
	mux.HandleFunc("/login", servePage("login.html"))
	mux.HandleFunc("/leagues-search", servePage("leagues.html"))
	mux.HandleFunc("/league", servePage("league.html"))
	mux.HandleFunc("/my-leagues", servePage("my-leagues.html"))
	mux.HandleFunc("/edit-team", servePage("edit-team.html"))
	mux.HandleFunc("/pro-player-search", servePage("pro-players.html"))
	// Create (/edit-league) and edit (/edit-league/{id}) share one page.
	mux.HandleFunc("/edit-league", servePage("edit-league.html"))
	mux.HandleFunc("/edit-league/", servePage("edit-league.html"))
	mux.HandleFunc("/create-league", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/edit-league", http.StatusMovedPermanently)
	})

	// Static File Server
	// Mounted at "/" so it serves index.html for the root and any other
	// static assets (CSS, images, etc.) not claimed by an explicit route above.
	fs := http.FileServer(http.Dir("./public"))
	mux.Handle("/", fs)

	return mux
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("[INFO] No .env file found or failed to load, falling back to system environment variables")
	}

	db, err := InitDB()
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// When a league starts, remove teams that are missing a player (see
	// enforceLeagueStart). Runs now and then every minute.
	go runStartChecks(db)

	// --- Startup Ingestion Prompt ---
	// The database is already seeded inside InitDB(). This prompt only runs
	// when INGEST_REMOTE=true and asks whether to kick off a live sync
	// against the Leaguepedia API in the background. Saying no (or pressing
	// Enter) starts the server immediately with the existing seeded data.
	if os.Getenv("INGEST_REMOTE") == "true" {
		fmt.Println("\n==================================================================")
		fmt.Println("⚠️  Live remote data ingestion from Leaguepedia Cargo API is")
		fmt.Println("   enabled. Due to Fandom rate limits and retry pacing, this")
		fmt.Println("   process may take SEVERAL MINUTES to complete.")
		fmt.Println("==================================================================")
		fmt.Print("Run live data ingestion now? (y/N): ")

		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))

		if input == "y" || input == "yes" {
			go func() {
				log.Println("[INGEST] Starting background live data ingestion...")
				if err := TriggerLiveIngestion(db); err != nil {
					log.Printf("[INGEST ERROR] Live data ingestion failed: %v", err)
				} else {
					log.Println("[INGEST COMPLETE] Live data ingestion completed successfully.")
				}
			}()
		} else {
			log.Println("[STARTUP] Live ingestion skipped — server starting with seeded data.")
		}
	}

	mux := setupRoutes(db)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server listening on port %s...", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Migration
// ---------------------------------------------------------------------------

// columnMigrations lists columns added to existing tables after their first
// release. CREATE TABLE IF NOT EXISTS does not alter existing tables, so each
// is added here when missing.
var columnMigrations = []struct{ table, column, ddl string }{
	{"leagues", "password_hash", `ALTER TABLE leagues ADD COLUMN password_hash VARCHAR(255)`},
	{"leagues", "end_date", `ALTER TABLE leagues ADD COLUMN end_date DATE`},
	{"roster_slots", "subbed_in_for", `ALTER TABLE roster_slots ADD COLUMN subbed_in_for VARCHAR(50)`},
	{"pro_match_stats", "points_awarded", `ALTER TABLE pro_match_stats ADD COLUMN points_awarded INTEGER DEFAULT 0`},
	{"leagues", "start_checked", `ALTER TABLE leagues ADD COLUMN start_checked INTEGER DEFAULT 0`},
}

// ensureColumns adds any missing columns from columnMigrations. It is a no-op
// when they all exist.
func ensureColumns(db *sql.DB) error {
	for _, m := range columnMigrations {
		var n int
		if err := db.QueryRow(
			`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, m.table, m.column,
		).Scan(&n); err != nil {
			return fmt.Errorf("checking %s.%s: %w", m.table, m.column, err)
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(m.ddl); err != nil {
			return fmt.Errorf("adding %s.%s: %w", m.table, m.column, err)
		}
	}
	return nil
}
