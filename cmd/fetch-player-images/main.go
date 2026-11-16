// fetch-player-images fills in pro_players.image_url from Leaguepedia for every
// player that does not have one yet. Players that already have an image are
// never touched, so the tool is safe to re-run.
//
// New players are also picked up automatically at the end of every live
// ingestion (see TriggerLiveIngestion); this tool is for running it on its own.
//
// Usage (from the project root):
//
//	go run ./cmd/fetch-player-images [-db ./data/fantasylol.db] [-dry-run] [-limit N]
//
// DB path precedence: -db flag, then DB_PATH (env or .env), then
// ./data/fantasylol.db. If FANDOM_USERNAME and FANDOM_BOT_PASS are set (env or
// .env) the tool logs in as that bot for friendlier rate limits.
package main

import (
	"database/sql"
	"flag"
	"log"
	"net/http"
	"net/http/cookiejar"
	"os"
	"time"

	"fantasylol/playerimages"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

func main() {
	_ = godotenv.Load()

	dbFlag := flag.String("db", "", "SQLite database path (default: $DB_PATH or ./data/fantasylol.db)")
	dryRun := flag.Bool("dry-run", false, "look images up but do not write to the database")
	limit := flag.Int("limit", 0, "only process the first N players missing an image (0 = all)")
	flag.Parse()

	dbPath := *dbFlag
	if dbPath == "" {
		dbPath = os.Getenv("DB_PATH")
	}
	if dbPath == "" {
		dbPath = "./data/fantasylol.db"
	}
	if _, err := os.Stat(dbPath); err != nil {
		log.Fatalf("database not found at %s: %v", dbPath, err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	// Wait for the running server's writes instead of failing with SQLITE_BUSY.
	if _, err := db.Exec(`PRAGMA busy_timeout = 10000`); err != nil {
		log.Fatalf("set busy_timeout: %v", err)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		log.Fatalf("cookie jar: %v", err)
	}
	c := &playerimages.Client{HTTP: &http.Client{Timeout: 30 * time.Second, Jar: jar}}
	if u, p := os.Getenv("FANDOM_USERNAME"), os.Getenv("FANDOM_BOT_PASS"); u != "" && p != "" {
		if err := c.Login(u, p); err != nil {
			log.Printf("[WARN] bot login failed (%v), continuing anonymously", err)
		} else {
			log.Printf("logged in as %s", u)
		}
	}

	if *dryRun {
		log.Println("dry run: nothing will be written")
	}
	res, err := playerimages.FillMissing(db, c, *limit, *dryRun)
	if err != nil {
		log.Fatalf("fetch player images: %v", err)
	}
	log.Printf("done: %d updated, %d without images, %d failed (of %d)",
		res.Updated, res.NotFound, res.Failed, res.Total)
	if res.Failed > 0 {
		os.Exit(1)
	}
}
