-- Set while an approval post is in flight, so two concurrent approvals (or an
-- approval racing a retry) never post the same reply twice. A value older than
-- two minutes is treated as a crashed post and may be taken over.
ALTER TABLE jobs ADD COLUMN posting_since INTEGER;
