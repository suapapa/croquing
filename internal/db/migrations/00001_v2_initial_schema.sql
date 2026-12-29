-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    keycloak_sub  TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL DEFAULT '',
    nickname      TEXT NOT NULL,
    avatar_url    TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'member',
    status        TEXT NOT NULL DEFAULT 'active',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    last_login_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_sessions (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    id_token      TEXT NOT NULL DEFAULT '',
    expires_at    DATETIME NOT NULL,
    created_at    DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires ON auth_sessions(expires_at);

CREATE TABLE IF NOT EXISTS lobby_archives (
    lobby_id              TEXT PRIMARY KEY,
    host_user_id          TEXT REFERENCES users(id) ON DELETE SET NULL,
    total_rounds          INTEGER NOT NULL DEFAULT 0,
    draw_duration_minutes INTEGER NOT NULL DEFAULT 5,
    phase                 TEXT NOT NULL DEFAULT 'WAITING',
    started_at            DATETIME,
    finished_at           DATETIME,
    created_at            DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS lobby_rounds (
    lobby_id        TEXT NOT NULL REFERENCES lobby_archives(lobby_id) ON DELETE CASCADE,
    round_number    INTEGER NOT NULL,
    pixabay_id      INTEGER NOT NULL,
    preview_url     TEXT NOT NULL,
    large_image_url TEXT NOT NULL,
    page_url        TEXT NOT NULL,
    width           INTEGER NOT NULL DEFAULT 0,
    height          INTEGER NOT NULL DEFAULT 0,
    photographer    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (lobby_id, round_number)
);

CREATE TABLE IF NOT EXISTS drawings (
    id           TEXT PRIMARY KEY,
    lobby_id     TEXT NOT NULL REFERENCES lobby_archives(lobby_id) ON DELETE CASCADE,
    round_number INTEGER NOT NULL,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_path    TEXT NOT NULL,
    thumb_path   TEXT NOT NULL,
    mime_type    TEXT NOT NULL,
    width        INTEGER NOT NULL DEFAULT 0,
    height       INTEGER NOT NULL DEFAULT 0,
    size_bytes   INTEGER NOT NULL DEFAULT 0,
    caption      TEXT NOT NULL DEFAULT '',
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL,
    UNIQUE (lobby_id, round_number, user_id)
);
CREATE INDEX IF NOT EXISTS idx_drawings_lobby_round ON drawings(lobby_id, round_number, created_at);
CREATE INDEX IF NOT EXISTS idx_drawings_user ON drawings(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS drawing_reactions (
    drawing_id TEXT NOT NULL REFERENCES drawings(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    emoji      TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (drawing_id, user_id, emoji)
);
CREATE INDEX IF NOT EXISTS idx_reactions_drawing ON drawing_reactions(drawing_id);

-- +goose Down
DROP INDEX IF EXISTS idx_reactions_drawing;
DROP TABLE IF EXISTS drawing_reactions;

DROP INDEX IF EXISTS idx_drawings_user;
DROP INDEX IF EXISTS idx_drawings_lobby_round;
DROP TABLE IF EXISTS drawings;

DROP TABLE IF EXISTS lobby_rounds;
DROP TABLE IF EXISTS lobby_archives;

DROP INDEX IF EXISTS idx_auth_sessions_expires;
DROP TABLE IF EXISTS auth_sessions;

DROP TABLE IF EXISTS users;
