DO $preserve$
BEGIN
  IF EXISTS (SELECT 1 FROM public.catalog_style_merge_receipts) THEN
    RAISE EXCEPTION 'cannot remove recorded curated style merge receipts';
  END IF;
END
$preserve$;
DROP FUNCTION public.apply_catalog_curated_style_merge(uuid,uuid,uuid[],text,text);
DROP TABLE public.catalog_style_merge_receipts;
