import { t } from '@/i18n'
/**
 * Cached-token fields are not defined identically across providers. The rate
 * uses cached reads divided by a provider-normalized total input, never
 * cached tokens divided by a raw `input_tokens` field blindly.
 */
export const CACHE_HIT_RATE_HINT =
  t('缓存命中率 = 缓存读取 Token ÷ 归一化总输入 Token。OpenAI / DeepSeek / Gemini 的输入 Token 已包含缓存读取；Anthropic 的 input_tokens 不含缓存读取与缓存写入，因此分母按 input_tokens + cache_read_input_tokens + cache_creation_input_tokens 计算。参考 OpenAI Prompt Caching、Anthropic Prompt Caching 与 DeepSeek Context Caching 官方 usage 字段；缓存写入不等于命中，命中率也不等于费用节省比例。')
