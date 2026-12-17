-- Posts the game client shows players: announcements and changelogs.
-- Admins write them in the API; players read those whose published time
-- has come, so a post can be scheduled ahead.
CREATE TABLE posts
(
    id         UUID PRIMARY KEY,
    -- see ds.PostKind: announcement | changelog; the service checks it
    kind       TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    -- Markdown, as admins write it
    body       TEXT        NOT NULL,
    -- the HTML the body renders to, made of the few tags the game client
    -- draws (see app/postdoc), which players get
    body_html  TEXT        NOT NULL,
    -- the game version a changelog is for, such as "0.6.0"; NULL if none
    version    TEXT,
    -- whether the client should make the post stand out
    highlight  BOOLEAN     NOT NULL DEFAULT false,
    -- when players get to see it; may be in the future
    published  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_posts_published ON posts (published);
