-- Curated labels only; no title observations are seeded.
INSERT INTO anime_features (feature_key, display_name, category, description, spoiler_sensitive, active)
VALUES
    ('world.magic_academy', 'Magic academy', 'SETTING',
     'A school that trains students in magic is a central setting, not a passing location.', false, true),
    ('world.dungeon_exploration', 'Dungeon exploration', 'SETTING',
     'Repeated exploration of a dungeon or labyrinth is central to the story, not just a single trial.', false, true);
