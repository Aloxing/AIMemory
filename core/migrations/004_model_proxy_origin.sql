-- Model proxy conversations are imported through the same canonical pipeline
-- as manual imports. Mark the existing proxy-generated records so the desktop
-- conversation explorer can keep them in a separate page category.

UPDATE conversations
SET metadata = json_set(metadata, '$.origin', 'model_proxy')
WHERE json_valid(metadata)
  AND COALESCE(json_extract(metadata, '$.imported'), 0) = 1
  AND COALESCE(json_extract(metadata, '$.origin'), '') = ''
  AND title LIKE '模型代理 · %';
