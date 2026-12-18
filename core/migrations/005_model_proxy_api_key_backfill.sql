-- Older model-proxy conversations predate storing caller metadata. Recover
-- the API key name/id from the matching access-log row when it is unambiguous
-- (exactly one proxy request completed within one second of the conversation
-- being recorded). Ambiguous or missing log rows stay unlabeled.

UPDATE conversations
SET metadata = json_set(
  metadata,
  '$.api_key_name', (
    SELECT l.actor
    FROM api_access_logs l
    WHERE l.method = 'POST'
      AND l.actor <> ''
      AND l.path = CASE
        WHEN COALESCE(json_extract(conversations.metadata, '$.format'), '') LIKE '%responses%' THEN '/v1/responses'
        ELSE '/v1/chat/completions'
      END
      AND julianday(l.created_at) >= julianday(conversations.created_at)
      AND julianday(l.created_at) - julianday(conversations.created_at) <= (1.0 / 86400.0)
    ORDER BY l.created_at
    LIMIT 1
  ),
  '$.api_key_id', (
    SELECT l.api_key_id
    FROM api_access_logs l
    WHERE l.method = 'POST'
      AND l.actor <> ''
      AND l.path = CASE
        WHEN COALESCE(json_extract(conversations.metadata, '$.format'), '') LIKE '%responses%' THEN '/v1/responses'
        ELSE '/v1/chat/completions'
      END
      AND julianday(l.created_at) >= julianday(conversations.created_at)
      AND julianday(l.created_at) - julianday(conversations.created_at) <= (1.0 / 86400.0)
    ORDER BY l.created_at
    LIMIT 1
  ),
  '$.api_key_kind', (
    SELECT CASE
      WHEN l.api_key_id IS NOT NULL AND l.api_key_id <> '' THEN 'api_key'
      ELSE 'service'
    END
    FROM api_access_logs l
    WHERE l.method = 'POST'
      AND l.actor <> ''
      AND l.path = CASE
        WHEN COALESCE(json_extract(conversations.metadata, '$.format'), '') LIKE '%responses%' THEN '/v1/responses'
        ELSE '/v1/chat/completions'
      END
      AND julianday(l.created_at) >= julianday(conversations.created_at)
      AND julianday(l.created_at) - julianday(conversations.created_at) <= (1.0 / 86400.0)
    ORDER BY l.created_at
    LIMIT 1
  )
)
WHERE COALESCE(json_extract(metadata, '$.origin'), '') = 'model_proxy'
  AND COALESCE(json_extract(metadata, '$.api_key_name'), '') = ''
  AND (
    SELECT COUNT(*)
    FROM api_access_logs l
    WHERE l.method = 'POST'
      AND l.actor <> ''
      AND l.path = CASE
        WHEN COALESCE(json_extract(conversations.metadata, '$.format'), '') LIKE '%responses%' THEN '/v1/responses'
        ELSE '/v1/chat/completions'
      END
      AND julianday(l.created_at) >= julianday(conversations.created_at)
      AND julianday(l.created_at) - julianday(conversations.created_at) <= (1.0 / 86400.0)
  ) = 1;
