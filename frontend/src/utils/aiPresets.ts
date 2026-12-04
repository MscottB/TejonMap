export interface AIProviderPreset {
  id: string
  labelKey: 'ai.providerOpenai' | 'ai.providerGemini' | 'ai.providerAnthropic' | 'ai.providerAzure' | 'ai.providerOpenrouter' | 'ai.providerOllama' | 'ai.providerLmstudio' | 'ai.providerCustom'
  baseUrl: string
  defaultModel: string
  suggestedModels: string[]
  requiresApiKey: boolean
  isLocal: boolean
  apiKeyPlaceholder: string
  apiKeyPlaceholderKey?: 'ai.placeholderAzureKey' | 'ai.placeholderOllamaKey' | 'ai.placeholderLmStudioKey'
  baseUrlPlaceholder: string
  baseUrlPlaceholderKey?: 'ai.placeholderAzureUrl' | 'ai.placeholderCustomUrl'
  hintKey?: 'ai.azureHint' | 'ai.keyOptionalHint'
}

export const AI_PROVIDER_PRESETS: AIProviderPreset[] = [
  {
    id: 'openai',
    labelKey: 'ai.providerOpenai',
    baseUrl: 'https://api.openai.com/v1',
    defaultModel: 'gpt-4o-mini',
    suggestedModels: ['gpt-4o-mini', 'gpt-4.1-mini', 'gpt-4.1', 'o4-mini'],
    requiresApiKey: true,
    isLocal: false,
    apiKeyPlaceholder: 'sk-...',
    baseUrlPlaceholder: 'https://api.openai.com/v1',
  },
  {
    id: 'gemini',
    labelKey: 'ai.providerGemini',
    baseUrl: 'https://generativelanguage.googleapis.com/v1beta/openai',
    defaultModel: 'gemini-2.5-flash',
    suggestedModels: ['gemini-2.5-flash', 'gemini-2.5-pro', 'gemini-2.0-flash'],
    requiresApiKey: true,
    isLocal: false,
    apiKeyPlaceholder: 'AIza...',
    baseUrlPlaceholder: 'https://generativelanguage.googleapis.com/v1beta/openai',
  },
  {
    id: 'anthropic',
    labelKey: 'ai.providerAnthropic',
    baseUrl: 'https://api.anthropic.com/v1',
    defaultModel: 'claude-sonnet-5-5',
    suggestedModels: ['claude-sonnet-5-5', 'claude-opus-5-5', 'claude-haiku-5-5'],
    requiresApiKey: true,
    isLocal: false,
    apiKeyPlaceholder: 'sk-ant-...',
    baseUrlPlaceholder: 'https://api.anthropic.com/v1',
  },
  {
    id: 'azure',
    labelKey: 'ai.providerAzure',
    baseUrl: '',
    defaultModel: 'gpt-4o-mini',
    suggestedModels: ['gpt-4o-mini', 'gpt-4o', 'gpt-4.1'],
    requiresApiKey: true,
    isLocal: false,
    apiKeyPlaceholder: 'Azure API key',
    apiKeyPlaceholderKey: 'ai.placeholderAzureKey',
    baseUrlPlaceholder: 'https://<recurso>.openai.azure.com/openai/deployments/<deployment>?api-version=2024-10-21',
    baseUrlPlaceholderKey: 'ai.placeholderAzureUrl',
    hintKey: 'ai.azureHint',
  },
  {
    id: 'openrouter',
    labelKey: 'ai.providerOpenrouter',
    baseUrl: 'https://openrouter.ai/api/v1',
    defaultModel: 'openai/gpt-4o-mini',
    suggestedModels: ['openai/gpt-4o-mini', 'google/gemini-2.5-flash'],
    requiresApiKey: true,
    isLocal: false,
    apiKeyPlaceholder: 'sk-or-...',
    baseUrlPlaceholder: 'https://openrouter.ai/api/v1',
  },
  {
    id: 'ollama',
    labelKey: 'ai.providerOllama',
    baseUrl: 'http://localhost:11434/v1',
    defaultModel: 'llama3.1',
    suggestedModels: ['llama3.1', 'qwen2.5-coder:14b', 'mistral'],
    requiresApiKey: false,
    isLocal: true,
    apiKeyPlaceholder: 'ollama (opcional)',
    apiKeyPlaceholderKey: 'ai.placeholderOllamaKey',
    baseUrlPlaceholder: 'http://localhost:11434/v1',
    hintKey: 'ai.keyOptionalHint',
  },
  {
    id: 'lmstudio',
    labelKey: 'ai.providerLmstudio',
    baseUrl: 'http://localhost:1234/v1',
    defaultModel: 'local-model',
    suggestedModels: ['local-model'],
    requiresApiKey: false,
    isLocal: true,
    apiKeyPlaceholder: 'lm-studio (opcional)',
    apiKeyPlaceholderKey: 'ai.placeholderLmStudioKey',
    baseUrlPlaceholder: 'http://localhost:1234/v1',
    hintKey: 'ai.keyOptionalHint',
  },
  {
    id: 'custom',
    labelKey: 'ai.providerCustom',
    baseUrl: '',
    defaultModel: '',
    suggestedModels: [],
    requiresApiKey: false,
    isLocal: false,
    apiKeyPlaceholder: 'sk-...',
    baseUrlPlaceholder: 'https://tu-endpoint.com/v1',
    baseUrlPlaceholderKey: 'ai.placeholderCustomUrl',
  },
]

export const AI_PRESET_MAP: Record<string, AIProviderPreset> = Object.fromEntries(
  AI_PROVIDER_PRESETS.map((p) => [p.id, p])
)

const REMOTE_AI_PRESET_IDS = new Set(['openai', 'gemini', 'anthropic', 'azure', 'openrouter'])

/** Reports whether a provider preset targets a remote cloud API rather than local or custom endpoints. */
export function isRemoteAIPreset(providerId: string): boolean {
  return REMOTE_AI_PRESET_IDS.has(providerId.trim().toLowerCase())
}

/** Mirrors backend policy.IsLoopbackURL: accepts http(s) URLs without userinfo targeting localhost or a loopback IP. */
export function isLoopbackAIUrl(rawUrl: string): boolean {
  const trimmed = rawUrl.trim()
  if (!trimmed) return false
  let u: URL
  try {
    u = new URL(trimmed)
  } catch {
    return false
  }
  if (u.username || u.password) return false
  if (u.protocol !== 'http:' && u.protocol !== 'https:') return false
  const host = u.hostname.replace(/^\[|\]$/g, '').toLowerCase()
  if (!host) return false
  if (host === 'localhost' || host === '::1' || host === '0:0:0:0:0:0:0:1') return true
  return /^127\.(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.(?:25[0-5]|2[0-4]\d|[01]?\d\d?)$/.test(
    host
  )
}
