DROP TABLE IF EXISTS game_scores;

-- One row per finished match, reported by the game server.
CREATE TABLE game_matches
(
    id                  UUID PRIMARY KEY,
    ranked              BOOL     NOT NULL,
    -- see enum at ds/game_match.go
    end_reason          TEXT        NOT NULL,
    rounds              INT         NOT NULL,
    game_server_version TEXT        NOT NULL DEFAULT '',
    started_at          TIMESTAMPTZ NOT NULL,
    ended_at            TIMESTAMPTZ NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CHECK (ended_at >= started_at),
    CHECK (rounds >= 0)
);

CREATE INDEX idx_game_matches_ended_at_ranked ON game_matches (ended_at) WHERE ranked;

CREATE TABLE match_results
(
    match_id       UUID        NOT NULL REFERENCES game_matches (id) ON DELETE CASCADE,
    -- see enum at ds/game_match.go
    player_type    TEXT        NOT NULL,
    -- the game server's player ID for this connection, links to game server logs
    player_id      UUID        NOT NULL,
    -- set only for player_type = 'user'
    user_id        UUID REFERENCES users (id),
    -- display name at the time of the match
    name           TEXT        NOT NULL,
    won            BOOLEAN     NOT NULL,
    score          INT         NOT NULL,
    client_version TEXT        NOT NULL DEFAULT '',

    PRIMARY KEY (match_id, player_id),
    CHECK (score >= 0),
    CHECK ((player_type = 'user') = (user_id IS NOT NULL))
);

CREATE INDEX idx_match_results_user_id ON match_results (user_id) WHERE user_id IS NOT NULL;
