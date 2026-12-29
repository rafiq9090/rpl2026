PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS seasons (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    name_bn     TEXT NOT NULL DEFAULT '',
    format_type TEXT NOT NULL DEFAULT 'GROUPS_2',
    rules_json  TEXT NOT NULL DEFAULT '{}',
    is_active   INTEGER NOT NULL DEFAULT 1,
    created_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS teams (
    id          TEXT PRIMARY KEY,
    season_id   TEXT NOT NULL REFERENCES seasons(id),
    name        TEXT NOT NULL,
    name_bn     TEXT NOT NULL DEFAULT '',
    short_name  TEXT NOT NULL,
    group_name  TEXT NOT NULL DEFAULT 'A',
    primary_hex TEXT NOT NULL DEFAULT '#009270',
    logo_url    TEXT NOT NULL DEFAULT '',
    banner_url  TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_teams_season ON teams(season_id, group_name);

CREATE TABLE IF NOT EXISTS players (
    id            TEXT PRIMARY KEY,
    team_id       TEXT NOT NULL REFERENCES teams(id),
    season_id     TEXT NOT NULL REFERENCES seasons(id),
    name          TEXT NOT NULL,
    name_bn       TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'ALL_ROUNDER',
    category      TEXT NOT NULL DEFAULT '',
    address       TEXT NOT NULL DEFAULT '',
    batting_hand  TEXT NOT NULL DEFAULT 'RHB',
    bowling_style TEXT NOT NULL DEFAULT '',
    photo_sm_url  TEXT NOT NULL DEFAULT '',
    photo_md_url  TEXT NOT NULL DEFAULT '',
    is_captain    INTEGER NOT NULL DEFAULT 0,
    is_wk         INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_players_team ON players(team_id);

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('ADMIN', 'SCORER')),
    password_hash TEXT NOT NULL,
    is_active     INTEGER NOT NULL DEFAULT 1,
    created_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ip_addr    TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS matches (
    id                   TEXT PRIMARY KEY,
    season_id            TEXT NOT NULL REFERENCES seasons(id),
    match_number         INTEGER NOT NULL,
    stage                TEXT NOT NULL DEFAULT 'GROUP',
    group_name           TEXT NOT NULL DEFAULT 'A',
    team_a_id            TEXT NOT NULL REFERENCES teams(id),
    team_b_id            TEXT NOT NULL REFERENCES teams(id),
    venue                TEXT NOT NULL DEFAULT 'Ramchandrapur Field',
    scheduled_at         INTEGER NOT NULL,
    overs_limit          INTEGER NOT NULL DEFAULT 12,
    max_overs_per_bowler INTEGER NOT NULL DEFAULT 3,
    status               TEXT NOT NULL DEFAULT 'UPCOMING'
                         CHECK (status IN ('UPCOMING', 'TOSS', 'LIVE', 'INNINGS_BREAK', 'COMPLETED', 'ABANDONED')),
    toss_winner_id       TEXT REFERENCES teams(id),
    toss_decision        TEXT CHECK (toss_decision IN ('BAT', 'BOWL')),
    team_a_xi_json       TEXT NOT NULL DEFAULT '[]',
    team_b_xi_json       TEXT NOT NULL DEFAULT '[]',
    winner_team_id       TEXT REFERENCES teams(id),
    result_type          TEXT NOT NULL DEFAULT '',
    result_summary       TEXT NOT NULL DEFAULT '',
    potm_player_id       TEXT REFERENCES players(id),
    revision             INTEGER NOT NULL DEFAULT 0,
    last_seq             INTEGER NOT NULL DEFAULT 0,
    active_scorer_id     TEXT REFERENCES users(id),
    scorer_lock_until    INTEGER NOT NULL DEFAULT 0,
    created_at           INTEGER NOT NULL,
    updated_at           INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_matches_season_status ON matches(season_id, status, scheduled_at);

CREATE TABLE IF NOT EXISTS match_events (
    id                  TEXT PRIMARY KEY,
    match_id            TEXT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    seq                 INTEGER NOT NULL,
    kind                TEXT NOT NULL CHECK (kind IN (
                            'ball', 'openers_set', 'strike_swap', 'bowler_change',
                            'retired_hurt', 'batter_return', 'penalty_runs',
                            'target_revised', 'innings_end', 'super_over_start'
                        )),
    innings             INTEGER NOT NULL,
    is_super_over       INTEGER NOT NULL DEFAULT 0,
    striker_id          TEXT,
    non_striker_id      TEXT,
    bowler_id           TEXT,
    runs_off_bat        INTEGER NOT NULL DEFAULT 0,
    penalty_type        TEXT NOT NULL DEFAULT 'none' CHECK (penalty_type IN ('none', 'wd', 'nb')),
    penalty_runs        INTEGER NOT NULL DEFAULT 0,
    bye_type            TEXT NOT NULL DEFAULT 'none' CHECK (bye_type IN ('none', 'bye', 'lb')),
    bye_runs            INTEGER NOT NULL DEFAULT 0,
    is_wicket           INTEGER NOT NULL DEFAULT 0,
    wicket_type         TEXT NOT NULL DEFAULT '',
    dismissed_player_id TEXT,
    fielder_id          TEXT,
    next_batter_id      TEXT,
    next_batter_end     TEXT NOT NULL DEFAULT 'striker',
    custom_note         TEXT NOT NULL DEFAULT '',
    payload_json        TEXT NOT NULL DEFAULT '{}',
    is_deleted          INTEGER NOT NULL DEFAULT 0,
    created_by          TEXT NOT NULL REFERENCES users(id),
    created_at          INTEGER NOT NULL,
    edited_at           INTEGER
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_match_events_active_seq
    ON match_events(match_id, seq) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_match_events_replay
    ON match_events(match_id, is_deleted, seq ASC);

CREATE TABLE IF NOT EXISTS match_snapshots (
    match_id      TEXT PRIMARY KEY REFERENCES matches(id) ON DELETE CASCADE,
    revision      INTEGER NOT NULL,
    snapshot_json TEXT NOT NULL,
    updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS season_standings (
    season_id     TEXT NOT NULL REFERENCES seasons(id),
    team_id       TEXT NOT NULL REFERENCES teams(id),
    group_name    TEXT NOT NULL DEFAULT 'A',
    played        INTEGER NOT NULL DEFAULT 0,
    won           INTEGER NOT NULL DEFAULT 0,
    lost          INTEGER NOT NULL DEFAULT 0,
    tied          INTEGER NOT NULL DEFAULT 0,
    no_result     INTEGER NOT NULL DEFAULT 0,
    points        INTEGER NOT NULL DEFAULT 0,
    runs_for      INTEGER NOT NULL DEFAULT 0,
    balls_faced   INTEGER NOT NULL DEFAULT 0,
    runs_against  INTEGER NOT NULL DEFAULT 0,
    balls_bowled  INTEGER NOT NULL DEFAULT 0,
    nrr           REAL NOT NULL DEFAULT 0.0,
    form_json     TEXT NOT NULL DEFAULT '[]',
    updated_at    INTEGER NOT NULL,
    PRIMARY KEY (season_id, team_id)
);

CREATE TABLE IF NOT EXISTS season_player_stats (
    season_id       TEXT NOT NULL REFERENCES seasons(id),
    player_id       TEXT NOT NULL REFERENCES players(id),
    team_id         TEXT NOT NULL REFERENCES teams(id),
    matches         INTEGER NOT NULL DEFAULT 0,
    innings_bat     INTEGER NOT NULL DEFAULT 0,
    not_outs        INTEGER NOT NULL DEFAULT 0,
    runs            INTEGER NOT NULL DEFAULT 0,
    balls_faced     INTEGER NOT NULL DEFAULT 0,
    fours           INTEGER NOT NULL DEFAULT 0,
    sixes           INTEGER NOT NULL DEFAULT 0,
    highest_score   INTEGER NOT NULL DEFAULT 0,
    highest_not_out INTEGER NOT NULL DEFAULT 0,
    fifties         INTEGER NOT NULL DEFAULT 0,
    hundreds        INTEGER NOT NULL DEFAULT 0,
    innings_bowl    INTEGER NOT NULL DEFAULT 0,
    balls_bowled    INTEGER NOT NULL DEFAULT 0,
    maidens         INTEGER NOT NULL DEFAULT 0,
    runs_conceded   INTEGER NOT NULL DEFAULT 0,
    wickets         INTEGER NOT NULL DEFAULT 0,
    best_bowl_wkts  INTEGER NOT NULL DEFAULT 0,
    best_bowl_runs  INTEGER NOT NULL DEFAULT 999,
    catches         INTEGER NOT NULL DEFAULT 0,
    stumpings       INTEGER NOT NULL DEFAULT 0,
    run_outs        INTEGER NOT NULL DEFAULT 0,
    updated_at      INTEGER NOT NULL,
    PRIMARY KEY (season_id, player_id)
);
CREATE INDEX IF NOT EXISTS idx_player_stats_runs ON season_player_stats(season_id, runs DESC);
CREATE INDEX IF NOT EXISTS idx_player_stats_wkts ON season_player_stats(season_id, wickets DESC, runs_conceded ASC);

CREATE TABLE IF NOT EXISTS audit_logs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_id    TEXT,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    meta_json   TEXT NOT NULL DEFAULT '{}',
    ip_addr     TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_logs(created_at DESC);

CREATE TABLE IF NOT EXISTS sponsors (
    id          TEXT PRIMARY KEY,
    season_id   TEXT NOT NULL REFERENCES seasons(id),
    name        TEXT NOT NULL,
    tagline     TEXT NOT NULL DEFAULT '',
    media_type  TEXT NOT NULL DEFAULT 'IMAGE',
    image_url   TEXT NOT NULL DEFAULT '',
    poster_url  TEXT NOT NULL DEFAULT '',
    link_url    TEXT NOT NULL DEFAULT '',
    placement   TEXT NOT NULL DEFAULT 'ALL',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_active   INTEGER NOT NULL DEFAULT 1,
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sponsors_season ON sponsors(season_id, is_active, sort_order);
