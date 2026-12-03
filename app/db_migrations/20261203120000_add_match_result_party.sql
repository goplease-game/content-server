-- The party each player fielded, snapshotted at the match start with every
-- ability and status in full (see game-server/party.MatchSnapshot): later
-- edits to the roster or to the game's abilities do not change it.
-- NULL for matches reported before snapshots existed.
ALTER TABLE match_results
    ADD COLUMN party JSONB;
