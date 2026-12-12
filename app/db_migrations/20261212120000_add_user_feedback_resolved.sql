-- Whether the team has dealt with the feedback: an admin marks it resolved
-- in the dashboard, which lists unresolved feedback by default.
ALTER TABLE user_feedback
    ADD COLUMN resolved BOOLEAN NOT NULL DEFAULT false;
