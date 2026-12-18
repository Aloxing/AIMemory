-- Default retention policy for model-proxy request records. Existing proxy
-- conversations are measured lazily the first time the retention pass runs.
INSERT OR IGNORE INTO app_settings(key, value, updated_at)
VALUES (
  'retention',
  '{"model_proxy_max_mb":1024,"model_proxy_max_records":2000}',
  strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
);
