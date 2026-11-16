-- =============================================================================
-- seed_demo_leagues.sql — Demo/filler data for the Leagues search page.
--
-- Loaded manually by seed-demo.sh (NOT on server startup). Safe to re-run:
-- leagues are matched by name and users by username, so nothing is duplicated.
-- Note: re-running re-adds any demo members who were kicked or left.
--
-- Leagues are inserted oldest first (by start date), so the oldest leagues get
-- the lowest IDs. Start/end dates are relative to the day the script runs.
-- Five leagues are already concluded (hidden from search by default).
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

-- seq (insert order, oldest first), name, owner, max teams,
-- start offset, end offset, private (1/0)
WITH v(seq, name, owner, max_teams, start_off, end_off, pw) AS (VALUES
    ( 1, 'Spring Kickoff Classic',   'demo03',  8, '-120 days', '-60 days',  0),  -- concluded
    ( 2, 'Iron Jungle Invitational', 'demo05', 10,  '-90 days', '-30 days',  1),  -- concluded
    ( 3, 'Season Opener Cup',        'demo01',  6,  '-75 days', '-45 days',  0),  -- concluded
    ( 4, 'Bronze League Brawl',      'demo02',  8,  '-45 days', '-15 days',  0),  -- concluded
    ( 5, 'Old Guard',                'demo05', 10,  '-30 days', '+20 days',  1),
    ( 6, 'Last Split Standing',      'demo04', 12,  '-20 days',  '-1 days',  0),  -- ended yesterday
    ( 7, 'Ends Today Tourney',       'demo03',  6,  '-14 days',  '+0 days',  0),  -- last day is today
    ( 8, 'Quarterfinal Crew',        'demo04',  4,  '-10 days', '+10 days',  0),
    ( 9, 'Playoffs Bound',           'demo01',  6,   '-5 days', '+25 days',  0),
    (10, 'Spring Split Survivors',   'demo03',  8,   '-2 days', '+40 days',  0),
    (11, 'Day One Drafters',         'demo02',  8,   '+0 days', '+30 days',  0),
    (12, 'Jungle Gap',               'demo01',  4,   '+1 days', '+15 days',  1),
    (13, 'Mid Or Feed',              'demo02',  8,   '+2 days', '+20 days',  0),
    (14, 'Worlds Warriors',          'demo01',  8,   '+3 days', '+33 days',  0),
    (15, 'T1 Believers',             'demo02',  5,   '+4 days', '+24 days',  0),
    (16, 'Baron Nashors',            'demo02', 10,   '+5 days', '+35 days',  0),
    (17, 'Faker Fan Club',           'demo03',  6,   '+7 days', '+37 days',  1),
    (18, 'Summoners Rift Elite',     'demo04', 12,  '+10 days', '+50 days',  0),
    (19, 'Pentakill Party',          'demo05', 16,  '+14 days', '+44 days',  0),
    (20, 'LCK Legends',              'demo03',  8,  '+20 days', '+60 days',  0),
    (21, 'Rift Rivals',              'demo04', 14,  '+30 days', '+90 days',  1),
    (22, 'Dragon Soul Society',      'demo05', 10,  '+45 days', '+105 days', 0),
    (23, 'Nexus Defenders',          'demo01',  6,  '+60 days', '+120 days', 1)
)
INSERT INTO leagues (commissioner_id, name, max_teams, start_date, end_date, privacy, password_hash, created_at)
SELECT u.user_id, v.name, v.max_teams,
       date('now', 'localtime', v.start_off),
       date('now', 'localtime', v.end_off),
       CASE WHEN v.pw = 1 THEN 'Private' ELSE 'Public' END,
       CASE WHEN v.pw = 1 THEN '$2a$10$WaZEsvInFrX35F.VYIz9O.hDIKgTyzN9FM9qpoPlFc8Vo6n2.Bspy' END,
       -- created a week before it starts (or now, if that would be in the future)
       MIN(datetime('now', v.start_off, '-7 days'), datetime('now'))
FROM v
JOIN users u ON u.username = v.owner
WHERE NOT EXISTS (SELECT 1 FROM leagues l WHERE l.name = v.name)
ORDER BY v.seq;

-- Fill each league with demo01 .. demoNN (k = number of teams). Leagues where
-- k equals max teams are full.
WITH f(name, k) AS (VALUES
    ('Spring Kickoff Classic',   8),  -- full, concluded
    ('Iron Jungle Invitational', 6),
    ('Season Opener Cup',        5),
    ('Bronze League Brawl',      7),
    ('Old Guard',                9),
    ('Last Split Standing',     10),
    ('Ends Today Tourney',       4),
    ('Quarterfinal Crew',        4),  -- full, already started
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
    ('LCK Legends',              0),
    ('Rift Rivals',              7),
    ('Dragon Soul Society',      2),
    ('Nexus Defenders',          0)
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
-- Rosters and points for demo teams in leagues that have started (these show
-- up on the My Leagues "active" cards). Requires pro_players from seed.sql.
-- Each team gets one starter per position plus a Sub; roughly a third of the
-- subs are subbed in for one of the starters. Points are made-up demo values.
-- Only teams that have no roster yet are touched, so re-running is safe.
-- -----------------------------------------------------------------------------
WITH demo_teams AS (
    SELECT t.team_id
    FROM fantasy_teams t
    JOIN users u   ON u.user_id = t.user_id AND u.username LIKE 'demo__'
    JOIN leagues l ON l.league_id = t.league_id
    WHERE l.start_date <= date('now', 'localtime')
      AND NOT EXISTS (SELECT 1 FROM roster_slots r WHERE r.team_id = t.team_id)
),
ranked AS (
    SELECT player_id, role,
           ROW_NUMBER() OVER (PARTITION BY role ORDER BY player_id) AS rn,
           COUNT(*)     OVER (PARTITION BY role)                    AS n
    FROM pro_players
    WHERE role IN ('Top', 'Jungle', 'Mid', 'Bot', 'Support')
)
INSERT INTO roster_slots (team_id, player_id, role, subbed_in_for)
SELECT d.team_id, r.player_id, r.role, NULL
FROM demo_teams d
JOIN ranked r ON r.rn = (d.team_id % r.n) + 1
UNION ALL
SELECT d.team_id, r.player_id, 'Sub',
       CASE WHEN d.team_id % 3 = 0
            THEN CASE (d.team_id / 3) % 5
                     WHEN 0 THEN 'Top' WHEN 1 THEN 'Jungle' WHEN 2 THEN 'Mid'
                     WHEN 3 THEN 'Bot' ELSE 'Support' END
       END
FROM demo_teams d
JOIN ranked r ON r.role = CASE d.team_id % 5
                              WHEN 0 THEN 'Top' WHEN 1 THEN 'Jungle' WHEN 2 THEN 'Mid'
                              WHEN 3 THEN 'Bot' ELSE 'Support' END
             AND r.rn = ((d.team_id + 9) % r.n) + 1;

UPDATE fantasy_teams
SET total_points = 100 + ((team_id * 7919) % 4000) / 10.0
WHERE total_points = 0
  AND user_id IN (SELECT user_id FROM users WHERE username LIKE 'demo__')
  AND league_id IN (SELECT league_id FROM leagues WHERE start_date <= date('now', 'localtime'));

-- -----------------------------------------------------------------------------
-- Full rosters for a few other demo teams in leagues that have NOT started yet,
-- so the Edit Team page shows "Drafted by demoXX" next to working buttons when
-- logged in as demo01. demo01's own teams are left alone. Each targeted team
-- gets five starters plus a Sub (not subbed in), and no player is used twice in
-- a league: players already drafted in the league are skipped.
-- Only teams without a roster are touched, so re-running is safe.
-- -----------------------------------------------------------------------------
WITH targets AS (
    SELECT t.team_id, t.league_id,
           ROW_NUMBER() OVER (PARTITION BY t.league_id ORDER BY t.user_id) - 1 AS idx
    FROM fantasy_teams t
    JOIN leagues l ON l.league_id = t.league_id
    JOIN users u   ON u.user_id = t.user_id
    WHERE l.name IN ('Faker Fan Club', 'Summoners Rift Elite', 'Rift Rivals')
      AND l.start_date > date('now', 'localtime')
      AND u.username IN ('demo02', 'demo03', 'demo04')
      AND NOT EXISTS (SELECT 1 FROM roster_slots r WHERE r.team_id = t.team_id)
),
avail AS (
    SELECT l.league_id, p.player_id, p.role,
           ROW_NUMBER() OVER (PARTITION BY l.league_id, p.role ORDER BY p.player_id) AS rn
    FROM leagues l
    CROSS JOIN pro_players p
    WHERE l.league_id IN (SELECT league_id FROM targets)
      AND p.role IN ('Top', 'Jungle', 'Mid', 'Bot', 'Support')
      AND NOT EXISTS (
          SELECT 1 FROM roster_slots r
          JOIN fantasy_teams ft ON ft.team_id = r.team_id
          WHERE ft.league_id = l.league_id AND r.player_id = p.player_id)
)
INSERT INTO roster_slots (team_id, player_id, role, subbed_in_for)
SELECT tg.team_id, a.player_id, a.role, NULL
FROM targets tg
JOIN avail a ON a.league_id = tg.league_id AND a.rn = tg.idx + 1
UNION ALL
SELECT tg.team_id, a.player_id, 'Sub', NULL
FROM targets tg
JOIN avail a ON a.league_id = tg.league_id
            AND a.role = CASE tg.idx % 5
                             WHEN 0 THEN 'Top' WHEN 1 THEN 'Jungle' WHEN 2 THEN 'Mid'
                             WHEN 3 THEN 'Bot' ELSE 'Support' END
            AND a.rn = tg.idx + 4;
