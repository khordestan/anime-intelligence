-- Existing observations or preferences prevent deletion through foreign keys.
DELETE FROM anime_features
WHERE feature_key IN ('world.magic_academy', 'world.dungeon_exploration');
