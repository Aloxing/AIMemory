export interface ProtocolDefinition {
  id: string
  name: string
  display_name: string
  api_version: string | null
  endpoint: string | null
  authentication_type: string | null
  description: string
  request_schema: any
  response_schema: any
  features: Record<string, any>
  enabled: boolean
  metadata: Record<string, any>
  created_at: string
  updated_at: string
}

export interface RoleDefinition {
  id: string
  name: string
  description: string
  built_in: boolean
  metadata: Record<string, any>
}

export interface ChannelDefinition {
  id: string
  name: string
  display_name: string
  description: string
  visibility: string
  sort_order: number
  raw_provider_channels: string[]
  is_custom: boolean
  built_in: boolean
  metadata: Record<string, any>
  created_at: string
  updated_at: string
}

export interface Descriptor {
  name: string
  display_name?: string
  description: string
  category?: string
  storage?: string
}

export interface ParameterDescriptor {
  name: string
  classification: string
  canonical_field: string
  protocols: string[]
  description: string
  read_only?: boolean
}

export interface AdapterDescriptor {
  id: string
  protocol: string
  display_name: string
  import_status: string
  request_conversion: string
  stream_conversion: string
  request_shape: string
  content_mapping: string[]
  notes: string
}

export interface ReasoningValues {
  modes: Descriptor[]
  efforts: Descriptor[]
  summaries: Descriptor[]
  visibility: Descriptor[]
  rules: string[]
}

export interface Registry {
  protocols: ProtocolDefinition[]
  roles: RoleDefinition[]
  channels: ChannelDefinition[]
  content_part_types: Descriptor[]
  item_types: Descriptor[]
  reasoning: ReasoningValues
  parameters: ParameterDescriptor[]
  multimodal: Descriptor[]
  adapters: AdapterDescriptor[]
  unknown_fields_policy: string
}
