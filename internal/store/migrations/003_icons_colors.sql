-- A note can carry an icon (a name from the app's icon set); a folder can
-- override its automatic colour (a palette name). Empty means "default".
ALTER TABLE notes ADD COLUMN icon TEXT NOT NULL DEFAULT '';
ALTER TABLE folders ADD COLUMN color TEXT NOT NULL DEFAULT '';
