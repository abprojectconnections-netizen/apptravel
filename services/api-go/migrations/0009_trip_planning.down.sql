ALTER TABLE trip_day_items
  DROP COLUMN end_time_label;

ALTER TABLE saved_trips
  DROP COLUMN start_date,
  DROP COLUMN name;
