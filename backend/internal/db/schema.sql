-- Runs as one implicit transaction; the lock serialises parallel starters (replicas, test packages),
-- which would otherwise race on CREATE ... IF NOT EXISTS.
SELECT pg_advisory_xact_lock(7311);

CREATE TABLE IF NOT EXISTS timelines (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        text UNIQUE NOT NULL,
    title       text NOT NULL,
    description text NOT NULL DEFAULT '',
    owner_sub   text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- shortcut: image bytes live in Postgres; fine for small sites, move to object storage when images grow past a few GB.
CREATE TABLE IF NOT EXISTS images (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_sub    text NOT NULL,
    content_type text NOT NULL,
    data         bytea NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS events (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id    uuid NOT NULL REFERENCES timelines ON DELETE CASCADE,
    title          text NOT NULL,
    event_date     date NOT NULL,
    date_precision text NOT NULL CHECK (date_precision IN ('year', 'month', 'day')),
    body           text NOT NULL DEFAULT '',
    image_id       uuid NULL REFERENCES images ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE events ADD COLUMN IF NOT EXISTS story jsonb NOT NULL DEFAULT '[]';
-- license / credit references: [{type: text|image, text, url}]
ALTER TABLE events ADD COLUMN IF NOT EXISTS licenses jsonb NOT NULL DEFAULT '[]';

-- public = listed on the home page; a hidden timeline is still reachable by its slug
ALTER TABLE timelines ADD COLUMN IF NOT EXISTS public boolean NOT NULL DEFAULT true;
-- owner's display name at creation, shown as the author
ALTER TABLE timelines ADD COLUMN IF NOT EXISTS owner_name text NOT NULL DEFAULT '';

-- false: stored before uploads were re-encoded (EXIF/GPS kept, full size); Store.CleanOld fixes these once
ALTER TABLE images ADD COLUMN IF NOT EXISTS clean boolean NOT NULL DEFAULT false;

-- languages: lang is the language of the main texts; translations hold the same texts in other languages.
-- default_lang ('' = lang) is shown when the reader's browser asks for none of the timeline's languages.
ALTER TABLE timelines ADD COLUMN IF NOT EXISTS lang text NOT NULL DEFAULT 'en';
ALTER TABLE timelines ADD COLUMN IF NOT EXISTS default_lang text NOT NULL DEFAULT '';
-- {lang: {title, description}}
ALTER TABLE timelines ADD COLUMN IF NOT EXISTS translations jsonb NOT NULL DEFAULT '{}';
-- {lang: {title, body, story}}; empty fields fall back to the main text
ALTER TABLE events ADD COLUMN IF NOT EXISTS translations jsonb NOT NULL DEFAULT '{}';

CREATE INDEX IF NOT EXISTS events_timeline_idx ON events (timeline_id, event_date, created_at);
CREATE INDEX IF NOT EXISTS timelines_owner_idx ON timelines (owner_sub);

-- OAuth 2.1 authorization server for MCP clients. Only SHA-256 hashes of secrets, codes and tokens are stored.
CREATE TABLE IF NOT EXISTS oauth_clients (
    id            text PRIMARY KEY,
    secret_hash   text NULL,
    client_name   text NOT NULL DEFAULT '',
    redirect_uris text[] NOT NULL,
    grant_types   text[] NOT NULL,
    auth_method   text NOT NULL CHECK (auth_method IN ('none', 'client_secret_post', 'client_secret_basic')),
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- one row per consent; revoking it kills every code and token issued from it
CREATE TABLE IF NOT EXISTS oauth_grants (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id    text NOT NULL REFERENCES oauth_clients ON DELETE CASCADE,
    user_sub     text NOT NULL,
    user_name    text NOT NULL DEFAULT '',
    user_email   text NOT NULL DEFAULT '',
    scope        text NOT NULL,
    resource     text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NULL,
    revoked_at   timestamptz NULL
);
CREATE INDEX IF NOT EXISTS oauth_grants_user_idx ON oauth_grants (user_sub);

CREATE TABLE IF NOT EXISTS oauth_codes (
    hash           text PRIMARY KEY,
    grant_id       uuid NOT NULL REFERENCES oauth_grants ON DELETE CASCADE,
    redirect_uri   text NOT NULL,
    code_challenge text NOT NULL,
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz NULL
);

CREATE TABLE IF NOT EXISTS oauth_tokens (
    hash       text PRIMARY KEY,
    kind       text NOT NULL CHECK (kind IN ('access', 'refresh')),
    grant_id   uuid NOT NULL REFERENCES oauth_grants ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz NULL, -- refresh token already rotated
    revoked_at timestamptz NULL
);
CREATE INDEX IF NOT EXISTS oauth_tokens_grant_idx ON oauth_tokens (grant_id);
