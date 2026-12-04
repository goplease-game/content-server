-- Abilities: a mirror of game-server/ability, written by SyncAbilities
-- on every server start. Rows are never deleted, so foreign keys stay valid;
-- an ability that left the game is disabled instead.
CREATE TABLE abilities
(
    id          TEXT PRIMARY KEY,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL,
    -- see enum at game-server/ability: basic | active | passive
    kind        TEXT        NOT NULL,
    -- see enum at game-server/ability: any | melee | ranged
    attack_req  TEXT        NOT NULL,
    enabled     BOOL        NOT NULL DEFAULT TRUE,
    sort_order  INT         NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE parties
(
    id          UUID PRIMARY KEY,
    -- NULL for the built-in default party
    owner_id    UUID REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    -- a short line the player writes; the roster shows it. The default
    -- party's comes from game-server/party.
    description TEXT        NOT NULL DEFAULT '',
    is_default  BOOL        NOT NULL DEFAULT FALSE,
    -- recomputed on every change and after every SyncAbilities
    valid       BOOL        NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ,

    CHECK (is_default = (owner_id IS NULL))
);

CREATE INDEX idx_parties_owner_id ON parties (owner_id);
CREATE UNIQUE INDEX idx_parties_single_default ON parties (is_default) WHERE is_default;

CREATE TABLE party_units
(
    id           UUID PRIMARY KEY,
    party_id     UUID NOT NULL REFERENCES parties (id) ON DELETE CASCADE,
    slot         INT  NOT NULL,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    -- a portrait key known to game-server/party
    portrait     TEXT NOT NULL,
    -- see enum at game-server/party: melee | ranged
    attack_type  TEXT NOT NULL,
    -- see enum at game-server/party: physical | magic; always physical for melee
    attack_style TEXT NOT NULL DEFAULT 'physical',
    hp           INT  NOT NULL,
    atk          INT  NOT NULL,
    mp           INT  NOT NULL,

    UNIQUE (party_id, slot)
);

CREATE TABLE unit_abilities
(
    unit_id    UUID NOT NULL REFERENCES party_units (id) ON DELETE CASCADE,
    -- see enum at game-server/party: active_1 | active_2 | active_3 | passive
    slot       TEXT NOT NULL,
    ability_id TEXT NOT NULL REFERENCES abilities (id),

    PRIMARY KEY (unit_id, slot)
);

CREATE INDEX idx_unit_abilities_ability_id ON unit_abilities (ability_id);
