-- Preserve historical last-observed activity across server restarts and counter deltas between scans.
ALTER TABLE object_usage_stats ADD COLUMN last_observed_activity_at TEXT NOT NULL DEFAULT '';
ALTER TABLE object_usage_stats ADD COLUMN first_observed_at TEXT NOT NULL DEFAULT '';

UPDATE object_usage_stats
SET
    last_observed_activity_at = CASE
        WHEN last_write_at <> '' AND last_read_at <> '' THEN
            CASE WHEN last_write_at >= last_read_at THEN last_write_at ELSE last_read_at END
        WHEN last_write_at <> '' THEN last_write_at
        WHEN last_read_at <> '' THEN last_read_at
        ELSE ''
    END,
    first_observed_at = CASE
        WHEN captured_at <> '' THEN captured_at
        ELSE ''
    END;
