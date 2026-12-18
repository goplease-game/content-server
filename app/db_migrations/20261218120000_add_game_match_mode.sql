-- What kind of match it was: versus (two players, one may be a bot) or
-- endless (a run against the bot's ever-returning enemies). Each mode has
-- a leaderboard of its own; matches before this column were all versus.
ALTER TABLE game_matches
    ADD COLUMN mode TEXT NOT NULL DEFAULT 'versus';

CREATE INDEX idx_game_matches_ended_at_endless ON game_matches (ended_at) WHERE mode = 'endless';
