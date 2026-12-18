-- Align the seeded DeepSeek protocol metadata with the current official
-- DeepSeek API documentation. Existing databases keep their protocol rows
-- because protocol seeding uses INSERT OR IGNORE.

UPDATE protocols
SET features = json_set(
  features,
  '$.multimodal', json('true'),
  '$.structured_output', json('true'),
  '$.vision_models', json('["deepseek-flash"]'),
  '$.reasoning_effort_values', json('["none","low","high","max"]'),
  '$.default_reasoning_effort', 'high'
),
updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE id = 'deepseek_chat_completions';

UPDATE protocols
SET features = json_set(
  features,
  '$.multimodal', json('true'),
  '$.structured_output', json('true'),
  '$.vision_models', json('["deepseek-flash"]'),
  '$.reasoning_effort_values', json('["none","low","high","max"]'),
  '$.default_reasoning_effort', 'high',
  '$.parallel_tool_calls', 'always_on'
),
updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE id = 'deepseek_responses';
