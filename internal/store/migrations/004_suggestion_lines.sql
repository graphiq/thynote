-- Which line of the note a suggested task came from (a tasks.LineHash), so
-- the suggestion goes away when that line does. NULL for every other task,
-- and for suggestions made before this was recorded.
ALTER TABLE tasks ADD COLUMN source_line TEXT;
