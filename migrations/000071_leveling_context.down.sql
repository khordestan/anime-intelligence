-- Foreign keys prevent removing a feature while observations or preferences use it.
DELETE FROM anime_features
WHERE feature_key IN ('power.leveling_outside_game', 'power.leveling_in_game');
