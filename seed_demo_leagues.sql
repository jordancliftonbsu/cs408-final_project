-- =============================================================================
-- seed_demo_leagues.sql — Demo/filler data for the Leagues pages.
--
-- Loaded manually by seed-demo.sh (NOT on server startup or deploy). Use
-- seed-demo.sh --reset to wipe all leagues first. Safe to re-run without
-- --reset: leagues are matched by name and users by username, so nothing is
-- duplicated. Note: re-running re-adds any demo members who were kicked or left.
--
-- Every league starts shortly before the Worlds 2026 Play-In (2026-10-15) and
-- ends 2027-01-01, so all of them are in progress and the ingested Worlds games
-- count toward their standings. Dates are fixed, not relative to today.
-- Demo users: demo01 .. demo16, all with password "demopass1".
-- Private demo leagues also use the password "demopass1".
-- =============================================================================

INSERT OR IGNORE INTO users (username, email, password_hash) VALUES
    ('demo01', 'demo01@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo02', 'demo02@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo03', 'demo03@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo04', 'demo04@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo05', 'demo05@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo06', 'demo06@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo07', 'demo07@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo08', 'demo08@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo09', 'demo09@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo10', 'demo10@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo11', 'demo11@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo12', 'demo12@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo13', 'demo13@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo14', 'demo14@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo15', 'demo15@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy'),
    ('demo16', 'demo16@example.com', '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy');

-- seq (insert order), name, owner, max teams, start date, private (1/0).
-- All end on 2027-01-01.
WITH v(seq, name, owner, max_teams, start_date, pw) AS (VALUES
    ( 1, 'Spring Kickoff Classic',   'demo03',  8, '2026-10-01', 0),
    ( 2, 'Iron Jungle Invitational', 'demo05', 10, '2026-10-02', 1),
    ( 3, 'Season Opener Cup',        'demo01',  6, '2026-10-03', 0),
    ( 4, 'Bronze League Brawl',      'demo02',  8, '2026-10-04', 0),
    ( 5, 'Old Guard',                'demo05', 10, '2026-10-05', 1),
    ( 6, 'Last Split Standing',      'demo04', 12, '2026-10-06', 0),
    ( 7, 'Ends Today Tourney',       'demo03',  6, '2026-10-07', 0),
    ( 8, 'Quarterfinal Crew',        'demo04',  4, '2026-10-08', 0),
    ( 9, 'Playoffs Bound',           'demo01',  6, '2026-10-09', 0),
    (10, 'Spring Split Survivors',   'demo03',  8, '2026-10-10', 0),
    (11, 'Day One Drafters',         'demo02',  8, '2026-10-11', 0),
    (12, 'Jungle Gap',               'demo01',  4, '2026-10-12', 1),
    (13, 'Mid Or Feed',              'demo02',  8, '2026-10-12', 0),
    (14, 'Worlds Warriors',          'demo01',  8, '2026-10-13', 0),
    (15, 'T1 Believers',             'demo02',  5, '2026-10-13', 0),
    (16, 'Baron Nashors',            'demo02', 10, '2026-10-13', 0),
    (17, 'Faker Fan Club',           'demo03',  6, '2026-10-14', 1),
    (18, 'Summoners Rift Elite',     'demo04', 12, '2026-10-14', 0),
    (19, 'Pentakill Party',          'demo05', 16, '2026-10-14', 0),
    (20, 'LCK Legends',              'demo03',  8, '2026-10-14', 0),
    (21, 'Rift Rivals',              'demo04', 14, '2026-10-14', 1),
    (22, 'Dragon Soul Society',      'demo05', 10, '2026-10-14', 0),
    (23, 'Nexus Defenders',          'demo01',  6, '2026-10-14', 1)
)
INSERT INTO leagues (commissioner_id, name, max_teams, start_date, end_date, privacy, password_hash, created_at)
SELECT u.user_id, v.name, v.max_teams, v.start_date, '2027-01-01',
       CASE WHEN v.pw = 1 THEN 'Private' ELSE 'Public' END,
       CASE WHEN v.pw = 1 THEN '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy' END,
       -- created a week before it starts
       datetime(v.start_date, '-7 days')
FROM v
JOIN users u ON u.username = v.owner
WHERE NOT EXISTS (SELECT 1 FROM leagues l WHERE l.name = v.name)
ORDER BY v.seq;

-- Fill each league with demo01 .. demoNN (k = number of teams, at most 10).
-- Leagues where k equals max teams are full.
WITH f(name, k) AS (VALUES
    ('Spring Kickoff Classic',   8),  -- full
    ('Iron Jungle Invitational', 6),
    ('Season Opener Cup',        5),
    ('Bronze League Brawl',      7),
    ('Old Guard',                9),
    ('Last Split Standing',     10),
    ('Ends Today Tourney',       4),
    ('Quarterfinal Crew',        4),  -- full
    ('Playoffs Bound',           3),
    ('Spring Split Survivors',   5),
    ('Day One Drafters',         6),
    ('Jungle Gap',               4),  -- full
    ('Mid Or Feed',              8),  -- full
    ('Worlds Warriors',          3),
    ('T1 Believers',             3),
    ('Baron Nashors',           10),  -- full
    ('Faker Fan Club',           2),
    ('Summoners Rift Elite',     5),
    ('Pentakill Party',          1),
    ('LCK Legends',              2),
    ('Rift Rivals',              7),
    ('Dragon Soul Society',      2),
    ('Nexus Defenders',          3)
)
INSERT INTO fantasy_teams (league_id, user_id, team_name)
SELECT l.league_id, u.user_id, u.username || '''s Team'
FROM f
JOIN leagues l ON l.name = f.name
JOIN users u ON u.username LIKE 'demo__'
             AND CAST(substr(u.username, 5) AS INTEGER) BETWEEN 1 AND f.k
WHERE NOT EXISTS (
    SELECT 1 FROM fantasy_teams t WHERE t.league_id = l.league_id AND t.user_id = u.user_id
);

-- -----------------------------------------------------------------------------
-- Rosters for demo teams that have none yet. Requires pro_players from seed.sql.
-- Each team gets one starter per position plus a Sub, and no player is on two
-- teams in the same league (starters are picked by team position and league,
-- rotating through the players ranked by games played, so a user gets different
-- players in each league). Every third team has its sub
-- subbed in for one of the starters.
-- -----------------------------------------------------------------------------
WITH demo_teams AS (
    SELECT t.team_id, t.league_id,
           ROW_NUMBER() OVER (PARTITION BY t.league_id ORDER BY t.user_id) - 1 AS idx
    FROM fantasy_teams t
    JOIN users u ON u.user_id = t.user_id AND u.username LIKE 'demo__'
    WHERE NOT EXISTS (SELECT 1 FROM roster_slots r WHERE r.team_id = t.team_id)
),
ranked AS (
    SELECT p.player_id, p.role,
           ROW_NUMBER() OVER (
               PARTITION BY p.role
               ORDER BY (SELECT COUNT(*) FROM pro_match_stats m WHERE m.player_id = p.player_id) DESC,
                        p.player_id) - 1 AS rn,
           COUNT(*) OVER (PARTITION BY p.role) AS n,
           CASE p.role WHEN 'Top' THEN 0 WHEN 'Jungle' THEN 1 WHEN 'Mid' THEN 2
                       WHEN 'Bot' THEN 3 ELSE 4 END AS ri
    FROM pro_players p
    WHERE p.role IN ('Top', 'Jungle', 'Mid', 'Bot', 'Support')
)
INSERT INTO roster_slots (team_id, player_id, role, subbed_in_for)
SELECT d.team_id, r.player_id, r.role, NULL
FROM demo_teams d
JOIN ranked r ON r.rn = (d.idx + d.league_id * 5 + r.ri * 7) % r.n
UNION ALL
SELECT d.team_id, r.player_id, 'Sub',
       CASE WHEN d.idx % 3 = 0
            THEN CASE (d.idx / 3 + d.league_id) % 5
                     WHEN 0 THEN 'Top' WHEN 1 THEN 'Jungle' WHEN 2 THEN 'Mid'
                     WHEN 3 THEN 'Bot' ELSE 'Support' END
       END
FROM demo_teams d
JOIN ranked r ON r.ri = (d.idx + d.league_id) % 5
             AND r.rn = (10 + d.idx % 8 + d.league_id * 5 + r.ri * 7) % r.n;

-- -----------------------------------------------------------------------------
-- Credit points to demo teams the same way the app does on ingestion (see
-- awardTeamPoints in points.go): each game inside the league's date range is
-- credited to the teams that currently have the player active. Only demo teams
-- that have no credited points yet are touched.
-- -----------------------------------------------------------------------------
CREATE TEMP TABLE demo_pending AS
SELECT t.team_id
FROM fantasy_teams t
JOIN users u ON u.user_id = t.user_id AND u.username LIKE 'demo__'
WHERE NOT EXISTS (SELECT 1 FROM team_stat_points p WHERE p.team_id = t.team_id);

INSERT OR IGNORE INTO team_stat_points (team_id, stat_id, points)
SELECT t.team_id, m.stat_id, m.fantasy_points
FROM pro_match_stats m
JOIN roster_slots r ON r.player_id = m.player_id
     AND ((r.role != 'Sub' AND r.role != COALESCE(
              (SELECT s.subbed_in_for FROM roster_slots s WHERE s.team_id = r.team_id AND s.role = 'Sub'), ''))
          OR (r.role = 'Sub' AND r.subbed_in_for IS NOT NULL))
JOIN fantasy_teams t ON t.team_id = r.team_id
JOIN leagues l ON l.league_id = t.league_id
WHERE t.team_id IN (SELECT team_id FROM demo_pending)
  AND l.start_date IS NOT NULL
  AND date(m.match_date) >= l.start_date
  AND (l.end_date IS NULL OR date(m.match_date) <= l.end_date);

DROP TABLE demo_pending;

UPDATE fantasy_teams
SET total_points = COALESCE((SELECT SUM(p.points) FROM team_stat_points p WHERE p.team_id = fantasy_teams.team_id), 0.0);
