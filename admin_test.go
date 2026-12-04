package main

import (
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

// SetupTestDB initializes an isolated in-memory SQLite database using schema.sql
func SetupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("sqlite", "file::memory:?cache=shared&_fk=1")
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}

	schema, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatalf("failed to read schema.sql: %v", err)
	}

	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatalf("failed to execute schema.sql in test: %v", err)
	}

	return db
}

// TestSchemaValidation verifies tables and FK constraints
func TestSchemaValidation(t *testing.T) {
	db := SetupTestDB(t)
	defer db.Close()

	// Clear dependent child table first to satisfy foreign key constraints
	if _, err := db.Exec("DELETE FROM pro_match_stats; DELETE FROM pro_players;"); err != nil {
		t.Fatalf("failed to clear pro_players: %v", err)
	}

	// Insert test player record
	_, err := db.Exec(`
		INSERT INTO pro_players (handle, role, pro_team, region, image_url)
		VALUES (?, ?, ?, ?, ?)
	`, "Faker", "Lee Sang-hyeok", "Mid", "T1", "LCK", "https://example.com/faker.png")

	if err != nil {
		t.Fatalf("failed to insert pro player: %v", err)
	}
}

// TestSystemSettingsTracker verifies storing and retrieving the last_stats_update timestamp
func TestSystemSettingsTracker(t *testing.T) {
	db := SetupTestDB(t)
	defer db.Close()

	// Default fallback check
	lastUpdate, err := GetLastStatsUpdate(db)
	if err != nil {
		t.Fatalf("unexpected error reading initial last update: %v", err)
	}
	if lastUpdate == "" {
		t.Errorf("expected non-empty default last update timestamp")
	}

	// Set and verify update
	if err := SetLastStatsUpdate(db); err != nil {
		t.Fatalf("failed to set last stats update: %v", err)
	}

	updatedVal, err := GetLastStatsUpdate(db)
	if err != nil {
		t.Fatalf("failed to read updated last stats update: %v", err)
	}
	if updatedVal == lastUpdate {
		t.Errorf("expected updated timestamp, got unchanged value: %s", updatedVal)
	}
}

// TestFandomCredentials is a quick network check that the Fandom bot
// credentials in .env work: it logs in and asks for a few recent tournaments.
func TestFandomCredentials(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping network test in short mode")
	}

	// Only main() loads .env, so load it here for the Fandom credentials.
	_ = godotenv.Load()
	username, botPass := os.Getenv("FANDOM_USERNAME"), os.Getenv("FANDOM_BOT_PASS")
	if username == "" || botPass == "" {
		t.Fatal("FANDOM_USERNAME or FANDOM_BOT_PASS is missing from .env")
	}

	bot, err := NewBotClient(leaguepediaAPI)
	if err != nil {
		t.Fatalf("failed to create bot client: %v", err)
	}
	if err := bot.Login(username, botPass); err != nil {
		t.Fatalf("fandom login failed: %v", err)
	}

	params := url.Values{}
	params.Set("action", "cargoquery")
	params.Set("format", "json")
	params.Set("tables", "Tournaments")
	params.Set("fields", "Name, OverviewPage, DateStart")
	params.Set("order_by", "DateStart DESC")
	params.Set("limit", "5")

	rows, err := bot.ExecuteCargoQuery(params)
	if err != nil {
		t.Fatalf("tournament query failed: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("expected at least one recent tournament, got none")
	}
}
