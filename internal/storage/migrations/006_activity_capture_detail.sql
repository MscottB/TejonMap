-- Why a kind of activity could not be read, or a caveat about what was read (codes the UI explains).
ALTER TABLE activity_captures ADD COLUMN detail TEXT NOT NULL DEFAULT '';
