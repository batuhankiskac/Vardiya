-- A call on Kariyer Kapısı is its own job (one public body uses the same title
-- for many calls): the row stays with the call it shows, as 1232 did for İŞKUR.
UPDATE OR IGNORE jobs SET canonical_key = canonical_key || '|' || source_id
WHERE source = 'kariyerkapisi' AND source_id <> '' AND length(canonical_key) - length(replace(canonical_key, '|', '')) = 2;
