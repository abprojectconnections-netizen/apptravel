-- Manual trip planning ported from sabai_app: a trip can carry its own name and start date, and each activity an
-- optional end time. Additive only: existing trips keep NULLs and render exactly as before.
ALTER TABLE saved_trips
  ADD COLUMN name VARCHAR(120) NULL AFTER user_id,
  ADD COLUMN start_date DATE NULL AFTER days;

ALTER TABLE trip_day_items
  ADD COLUMN end_time_label VARCHAR(20) NULL AFTER time_label;
