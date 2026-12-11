-- Feedback players send from the game: a free text from the main menu or
-- the in-match menu. From a match it can come with the match's game log and
-- a screenshot of the game as it was when the feedback window opened.
CREATE TABLE user_feedback
(
    id             UUID PRIMARY KEY,
    -- NULL for a guest
    user_id        UUID REFERENCES users (id) ON DELETE CASCADE,
    text           TEXT        NOT NULL,
    -- where it was sent from, see ds.FeedbackSource: main_menu | match
    source         TEXT        NOT NULL,
    -- the game server's arena ID, when sent from a match
    match_id       TEXT,
    -- the client's build (commit) as it reports it
    client_version TEXT        NOT NULL DEFAULT '',
    -- the operating system the client runs on, as it reports it
    os             TEXT        NOT NULL DEFAULT '',
    -- the game log as a JSON file in files, NULL when not sent
    game_log_id    UUID REFERENCES files (id) ON DELETE SET NULL,
    -- a PNG of the game in files, NULL when not sent
    screenshot_id  UUID REFERENCES files (id) ON DELETE SET NULL,
    -- when the feedback was mailed to the team; NULL until it was
    mailed_at      TIMESTAMPTZ,
    -- why mailing it failed; NULL unless it did
    mail_error     TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_user_feedback_created_at ON user_feedback (created_at);
CREATE INDEX idx_user_feedback_user_id ON user_feedback (user_id);
