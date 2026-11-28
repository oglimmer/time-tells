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

CREATE INDEX IF NOT EXISTS events_timeline_idx ON events (timeline_id, event_date, created_at);
CREATE INDEX IF NOT EXISTS timelines_owner_idx ON timelines (owner_sub);
