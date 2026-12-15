-- Migrations 000033-000069 originally attached app.catalog_metadata_projection
-- to the reviewed merge functions with a function-level SET clause. Since
-- PostgreSQL 15 only a superuser can create that, so those files were revised
-- to omit it (see revisedMigrations in migrate.go). The clause was redundant:
-- the functions run as the schema owner, and catalog_metadata_projection_guard
-- admits the table owner's role. Databases migrated before the revision still
-- carry the setting, so remove it there. On a fresh install this finds nothing.
DO $marker$
DECLARE
  f regprocedure;
BEGIN
  FOR f IN
    SELECT p.oid::regprocedure
    FROM pg_proc p
    JOIN pg_namespace n ON n.oid = p.pronamespace
    WHERE n.nspname = 'public'
      AND 'app.catalog_metadata_projection=1' = ANY(p.proconfig)
  LOOP
    EXECUTE format('ALTER FUNCTION %s RESET app.catalog_metadata_projection', f);
  END LOOP;
END
$marker$;
