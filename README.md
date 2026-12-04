# FantasyLoL

A fantasy sports site for professional League of Legends. Users create or join
leagues, draft a team of five pro players plus a sub, and score points from the
pros' real match stats, which are pulled from [Leaguepedia](https://lol.fandom.com).

Built with Go (standard library HTTP server), SQLite, and static HTML pages
using Bootstrap 5. CS408 Full Stack final project.

## Features

- **Accounts:** register and log in (`/login`). Passwords are bcrypt-hashed and
  sessions use an HttpOnly cookie.
- **Leagues** (`/leagues-search`): search, filter, create, and join leagues.
  Private leagues need a password to join. Anyone can view any league.
- **League page** (`/league?id=N`): the league leaderboard, plus your own team if
  you are a member. You can swap your sub in for any starter, or put the starter back.
- **Edit Team** (`/edit-team?league=N`): draft one player per position plus a sub.
  A pro can be on only one team per league, and teams lock once the league starts.
- **League start:** a league's start date must be after today when it is created
  or edited. On the start date, any member whose team is missing a player in
  one of the six spots is removed. If the owner is removed, ownership passes to
  the member who joined first. A league left with no members is deleted.
- **My Leagues** (`/my-leagues`): your active leagues with your standing, plus
  your upcoming and past leagues.
- **Pro Players** (`/pro-player-search`): look up players by name, role, team,
  region, and KDA range. KDA = (kills + assists) / deaths, sorted highest first.
- **Pro Stats** (`/stats.html`): raw per-game stats for every ingested game.
- **Home page:** a sitewide leaderboard with the five highest-scoring teams in
  public leagues.

### How points work

Each game a pro plays earns fantasy points (see `scoring/scoring.go`):

| Stat | Points |
| --- | --- |
| Kill | +3 |
| Death | -1 |
| Assist | +2 |
| Creep score (CS) | +0.02 each |
| Triple / Quadra / Penta kill | +2 / +5 / +10 |
| Win | +5 |

A game's points go to a fantasy team only if:

- the game was played between the league's start and end dates (inclusive), and
- the player was **active** on that team when the game was ingested. The five
  starters are active, except a starter the sub has been swapped in for, who is
  replaced by the sub.

Points are credited once, when the game is ingested, and stored in
`team_stat_points`. Swapping your sub later does not change points you already
earned. The app credits new games at the end of every ingestion and once at
startup.

## Running locally

Requirements: Go 1.20+ (no C compiler needed; the SQLite driver is pure Go).
`sqlite3` is only needed for the demo-data script.

```bash
cp .env-example .env      # then fill in the values (see below)
./start.sh                # downloads modules, runs tests, starts the server
# or just:
go run .
```

The site runs at http://localhost:8080. On startup the app creates
`data/fantasylol.db` if needed, applies `schema.sql`, adds any columns that are
missing from an older database, and loads the pro players from `seed.sql`.
Existing data is never overwritten.

### Environment variables (`.env`)

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | HTTP port. |
| `DB_PATH` | `./data/fantasylol.db` | SQLite database file. |
| `INGEST_REMOTE` | `false` | When `true`, the server asks at startup whether to run a live ingestion. Leave `false` on the server: systemd has no terminal, so the prompt is skipped. |
| `COOKIE_SECURE` | `false` | Set to `true` when the site is served over HTTPS so the session cookie is only sent over HTTPS. |
| `FANDOM_USERNAME` | | Your main Fandom account name, e.g. `MyUser`. |
| `FANDOM_BOT_PASS` | | The full bot password Fandom generates, e.g. `MyUser@FantasyLoLBot12345abcdef`. |

`.env` holds secrets and is git-ignored. Never commit it.

### Fandom / Leaguepedia bot credentials

Ingestion needs a Fandom bot password:

1. Log in to your Leaguepedia (Fandom) account.
2. Go to [Special:BotPasswords](https://lol.fandom.com/wiki/Special:BotPasswords).
3. Click **Create**, enter a bot name (e.g. `FantasyLoLBot`), and select
   *High-volume editing (bot)* or *Basic rights*.
4. Put your account name and the generated password in `.env` as
   `FANDOM_USERNAME` and `FANDOM_BOT_PASS`.

### Tests

```bash
go test -short ./...    # unit tests, no network (also what ./test.sh and the deploy run)
go test -run TestFandomCredentials -v .   # checks your .env Fandom login works (needs network)
```

## Demo data

`seed-demo.sh` adds 16 demo users (`demo01` to `demo16`, password `demopass1`) and
23 leagues that run from before the Worlds 2026 Play-In (Oct 2026) to 2027-01-01,
with rosters and points. Private demo leagues also use the password `demopass1`.

```bash
./seed-demo.sh            # add demo users and leagues (skips any that already exist)
./seed-demo.sh --reset    # DELETES ALL leagues, teams and rosters first, then seeds
```

- `--reset` saves a backup first, at `<db>.pre-reset.bak`. Users, pro players and
  match stats are never deleted.
- Demo points come from the match stats already in the database, so ingest the
  Worlds 2026 games first (see below), or every team will show 0 points.
- The server must have started at least once with the current code so the
  schema is up to date. The script checks this and stops if it isn't.
- Windows / Git Bash: pass a relative path, e.g.
  `DB_PATH=data/fantasylol.db ./seed-demo.sh --reset`. The Windows `sqlite3`
  can't open `/c/...` style paths.

## Data ingestion

Ingestion downloads recent tournaments, games and player stats from the
Leaguepedia Cargo API for these regions: International, North America, Korea,
China and EMEA. It also fetches a portrait for any player without one, then
credits the new games' points to fantasy teams.

It is incremental. Only games after the `last_stats_update` timestamp in
`system_settings` are fetched, and that timestamp only advances when every region
succeeds. Fandom rate-limits the API, so a run takes **several minutes**.

### Manual ingestion

On the machine running the server:

```bash
./ingest.sh                                          # streams progress and logs
# or
curl -X POST http://localhost:8080/admin/stats/update
```

The `/admin/*` endpoints only accept requests made from the server itself
(localhost, not through nginx), so on EC2 run these over SSH.

Admin endpoints:

| Endpoint | Purpose |
| --- | --- |
| `POST /admin/stats/update` | Run a live ingestion. |
| `POST /admin/stats/reset-date` | Set `last_stats_update` back to 2026-01-01 so the next ingestion re-fetches the whole year. Games already imported are skipped. |

### Daily ingestion on EC2 (cron)

1. SSH into the server: `ssh -i ~/.ssh/your-key.pem ubuntu@your-ec2-ip`
2. Make the script executable: `chmod +x ~/fantasylol/ingest.sh`
3. Open the crontab editor with `crontab -e`. If asked to pick an editor, press
   1 for `/bin/nano`.
4. Add this line at the bottom (adjust paths if your project directory differs):
   ```
   0 0 * * * /home/ubuntu/fantasylol/ingest.sh >> /home/ubuntu/fantasylol/data/ingest.log 2>&1
   ```
   This runs ingestion every day at 12:00 AM UTC and logs to `data/ingest.log`.
5. Save and exit: `Ctrl + O`, `Enter`, then `Ctrl + X`.
6. Check the schedule with `crontab -l`.

## Deploying to EC2

### Prerequisites

1. Download your EC2 key pair (`.pem` file) from AWS.
2. Move it to your SSH directory and restrict its permissions:
   ```bash
   mv ~/Downloads/your-key.pem ~/.ssh/
   chmod 400 ~/.ssh/your-key.pem
   ```
3. Make sure `ssh ubuntu@your-ec2-host` works without a password prompt (for
   example with an entry in `~/.ssh/config`). The deploy script checks this first.

### One-time server setup

Copy the `deploy/` folder to the server and run the setup script once:

```bash
scp -r deploy ubuntu@your-ec2-host:~/
ssh ubuntu@your-ec2-host "sudo bash ~/deploy/setup-ec2.sh"
```

This installs nginx and sqlite3, creates `/home/ubuntu/fantasylol`, writes a
starter `.env`, installs the `fantasylol` systemd service, and configures nginx
to serve the site on port 80. Afterwards, edit `/home/ubuntu/fantasylol/.env` on
the server to add your Fandom credentials.

### Deploy

```bash
./deploy/configure_app.sh ubuntu@your-ec2-host
```

The deploy script:

1. runs `go test -short`,
2. builds a Linux binary locally,
3. stops the service,
4. uploads the binary, Go sources, `schema.sql`, `seed.sql`, the helper scripts
   and `public/`,
5. restarts the service.

The database on the server is never replaced or reset by a deploy. Things to know:

- **Deleted files are not removed from the server.** The deploy only uploads and
  overwrites. If you delete or rename a file locally, remove it on the server too.
- **The server's `.env` is not uploaded.** Edit it on the server, then run
  `sudo systemctl restart fantasylol`.
- To load or reset the demo leagues on the server, SSH in and run
  `cd ~/fantasylol && ./seed-demo.sh --reset`.
- Service logs: `sudo journalctl -u fantasylol -f`.

## Project layout

| Path | Contents |
| --- | --- |
| `main.go` | Database setup and migrations, routes, server startup. |
| `auth.go` | Register, login, logout, sessions, JSON helpers. |
| `leagues.go` | League search, create, edit, delete, My Leagues. |
| `membership.go` | Join, leave, kick member, transfer ownership. |
| `team.go` | Edit Team: view your lineup, search players, draft. |
| `league_view.go` | League leaderboard, sub swap, sitewide leaderboard, point crediting. |
| `players.go` | Pro Players search API with KDA. |
| `admin.go` | Admin ingestion endpoints and the stats API. |
| `ingest.go` | Leaguepedia API client and ingestion. |
| `scoring/` | Fantasy points formula. |
| `playerimages/` | Leaguepedia player portrait lookup. |
| `schema.sql`, `seed.sql` | Database schema and the pro player list (loaded at startup). |
| `seed_demo_leagues.sql`, `seed-demo.sh` | Demo users and leagues (manual). |
| `public/` | HTML pages, `css/styles.css`, `js/` and shared `partials/`. |
| `deploy/` | EC2 setup, deploy script, systemd and nginx configs. |
| `start.sh`, `test.sh`, `ingest.sh` | Local start, test plus build check, ingestion trigger. |
