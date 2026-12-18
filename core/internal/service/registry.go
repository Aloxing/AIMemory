package service

import (
	"context"

	"aimemory/internal/app"
)

type Descriptor struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description"`
	Category    string `json:"category,omitempty"`
	Storage     string `json:"storage,omitempty"`
}

type ParameterDescriptor struct {
	Name           string   `json:"name"`
	Classification string   `json:"classification"`
	CanonicalField string   `json:"canonical_field"`
	Protocols      []string `json:"protocols"`
	Description    string   `json:"description"`
	ReadOnly       bool     `json:"read_only,omitempty"`
}

type AdapterDescriptor struct {
	ID                string   `json:"id"`
	Protocol          string   `json:"protocol"`
	DisplayName       string   `json:"display_name"`
	ImportStatus      string   `json:"import_status"`
	RequestConversion string   `json:"request_conversion"`
	StreamConversion  string   `json:"stream_conversion"`
	RequestShape      string   `json:"request_shape"`
	ContentMapping    []string `json:"content_mapping"`
	Notes             string   `json:"notes"`
}

type ReasoningValues struct {
	Modes      []Descriptor `json:"modes"`
	Efforts    []Descriptor `json:"efforts"`
	Summaries  []Descriptor `json:"summaries"`
	Visibility []Descriptor `json:"visibility"`
	Rules      []string     `json:"rules"`
}

type Registry struct {
	Protocols        []app.Protocol        `json:"protocols"`
	Roles            []app.Role            `json:"roles"`
	Channels         []app.Channel         `json:"channels"`
	ContentPartTypes []Descriptor          `json:"content_part_types"`
	ItemTypes        []Descriptor          `json:"item_types"`
	Reasoning        ReasoningValues       `json:"reasoning"`
	Parameters       []ParameterDescriptor `json:"parameters"`
	Multimodal       []Descriptor          `json:"multimodal"`
	Adapters         []AdapterDescriptor   `json:"adapters"`
	UnknownFields    string                `json:"unknown_fields_policy"`
}

func (s *Service) Registry(ctx context.Context) (*Registry, error) {
	protocols, err := s.ListProtocols(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := s.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	channels, err := s.ListChannels(ctx)
	if err != nil {
		return nil, err
	}
	return &Registry{
		Protocols: protocols, Roles: roles, Channels: channels,
		ContentPartTypes: contentPartTypes, ItemTypes: itemTypes,
		Reasoning: reasoningValues, Parameters: parameterDefinitions,
		Multimodal: multimodalTypes, Adapters: adapterDescriptors,
		UnknownFields: "未知的顶层/消息/内容块字段都会保存在对应记录的 raw_payload 与 raw 文件中；标准化过程不会用转换结果覆盖原始请求或响应。",
	}, nil
}

var contentPartTypes = []Descriptor{
	{"text", "Text", "纯文本内容，是消息内容的基础类型。", "text", "message_parts.text"},
	{"image", "Image", "图像内容。二进制保存在 attachments/images，数据库保存元数据与引用。", "media", "attachments"},
	{"audio", "Audio", "音频内容。二进制保存在 attachments/audio。", "media", "attachments"},
	{"video", "Video", "视频内容。二进制保存在 attachments/video。", "media", "attachments"},
	{"file", "File", "PDF、文档等文件。二进制保存在 attachments/documents。", "media", "attachments"},
	{"json", "JSON", "结构化 JSON 内容，以文本形式保存并在 raw_payload 保留原始对象。", "structured", "message_parts.text"},
	{"reasoning", "Reasoning", "供应商返回的推理内容。与推理配置、摘要、不透明状态严格区分。", "reasoning", "reasoning_records"},
	{"reasoning_summary", "Reasoning Summary", "供应商返回的推理摘要。不得标记为完整推理过程。", "reasoning", "reasoning_records"},
	{"refusal", "Refusal", "模型拒绝响应的内容。", "text", "message_parts.text"},
	{"tool_call", "Tool Call", "工具调用请求。metadata 中保留 call_id、tool_name 与解析后的 arguments。", "tool", "tool_calls + message_parts"},
	{"tool_result", "Tool Result", "工具执行结果。metadata 中保留对应 call_id 与错误标记，输出同时写入 tool_results。", "tool", "tool_results + message_parts"},
	{"citation", "Citation", "引用、来源或 annotation 信息。", "structured", "message_parts.metadata"},
	{"untrusted_text", "Untrusted Text", "来源不可信或外部注入保护的文本。", "text", "message_parts.text"},
	{"custom", "Custom", "无法映射的供应商内容块，原始类型保存在 provider_type，原始对象保存在 raw_payload。", "extension", "message_parts.raw_payload"},
}

var itemTypes = []Descriptor{
	{"message", "Message", "对话消息项目，可包含 role、channel 与多个内容块。", "item", "messages / canonical_items"},
	{"function_call", "Function Call", "函数调用请求，保留 call_id、工具名与参数。", "tool", "tool_calls / canonical_items"},
	{"function_call_output", "Function Call Output", "函数调用结果。", "tool", "tool_results / canonical_items"},
	{"reasoning", "Reasoning", "推理项目。摘要、供应商内容和不透明状态独立保存。", "reasoning", "reasoning_records / canonical_items"},
	{"reasoning_summary", "Reasoning Summary", "推理摘要项目。", "reasoning", "canonical_items"},
	{"web_search_call", "Web Search Call", "内置网页搜索工具调用。", "builtin_tool", "canonical_items"},
	{"computer_call", "Computer Call", "内置计算机操作工具调用。", "builtin_tool", "canonical_items"},
	{"image_generation_call", "Image Generation Call", "内置图像生成工具调用。", "builtin_tool", "canonical_items"},
	{"custom_item", "Custom Item", "任意未知或供应商扩展项目；provider_type 与 raw_payload 完整保留。", "extension", "canonical_items"},
}

var reasoningValues = ReasoningValues{
	Modes: []Descriptor{
		{"off", "Off", "明确关闭推理。如果目标模型无法关闭推理，系统必须报告不支持，不能伪装成功。", "mode", ""},
		{"on", "On", "明确开启推理。", "mode", ""},
		{"adaptive", "Adaptive", "由模型根据任务复杂度与供应商规则决定推理程度。", "mode", ""},
		{"provider_default", "Provider Default", "未显式配置或把决定权交给供应商默认值。", "mode", ""},
	},
	Efforts: []Descriptor{
		{"none", "None", "不投入额外推理强度。", "effort", ""},
		{"minimal", "Minimal", "最小推理强度。", "effort", ""},
		{"low", "Low", "低推理强度。", "effort", ""},
		{"medium", "Medium", "中等推理强度。", "effort", ""},
		{"high", "High", "高推理强度。", "effort", ""},
		{"xhigh", "Extra High", "额外高强度（仅部分模型支持）。", "effort", ""},
		{"max", "Max", "最大推理强度（仅部分模型支持）。", "effort", ""},
		{"provider_default", "Provider Default", "由供应商决定推理强度。", "effort", ""},
	},
	Summaries: []Descriptor{
		{"none", "None", "不请求推理摘要。", "summary", ""},
		{"auto", "Auto", "由供应商决定是否生成摘要。", "summary", ""},
		{"detailed", "Detailed", "请求较详细的摘要（如协议支持）。", "summary", ""},
	},
	Visibility: []Descriptor{
		{"visible", "Visible", "供应商返回完整可见推理内容。", "visibility", ""},
		{"summary_only", "Summary Only", "供应商只返回摘要。", "visibility", ""},
		{"opaque", "Opaque", "供应商只返回不透明状态或加密块。", "visibility", ""},
		{"provider_dependent", "Provider Dependent", "可见性由具体模型与协议决定，不能假定。", "visibility", ""},
	},
	Rules: []string{
		"Reasoning Configuration / Reasoning Summary / Provider Returned Content / Opaque Reasoning State / Final Answer 必须分开保存。",
		"系统不得生成模型未返回的推理内容；模型只给摘要时只能保存摘要并标注 summary。",
		"签名思考块、encrypted_content、redacted_thinking 等必须保留原始字段与顺序。",
		"推理数据默认不进入 Context Builder，需要独立权限 reasoning:read 才能通过 API 读取。",
		"非思考模式必须确认目标模型支持关闭推理；不支持时报告不兼容，不得静默忽略。",
	},
}

var parameterDefinitions = []ParameterDescriptor{
	{"provider", "basic", "provider", []string{"*"}, "供应商标识。", false},
	{"model", "basic", "model", []string{"*"}, "供应商标识的具体模型名称。", false},
	{"protocol", "basic", "protocol", []string{"*"}, "请求使用的协议适配器。", false},
	{"endpoint", "basic", "endpoint", []string{"*"}, "协议端点。", false},
	{"api_version", "basic", "api_version", []string{"*"}, "协议 API 版本。", false},
	{"messages", "message", "messages", []string{"openai_chat_completions", "deepseek_chat_completions", "anthropic_messages", "openai_compatible"}, "消息数组，标准化为 Canonical Message。", false},
	{"input", "message", "input", []string{"openai_responses", "deepseek_responses"}, "Responses 输入，可为字符串或 items 数组。", false},
	{"instructions", "message", "instructions", []string{"openai_responses", "deepseek_responses"}, "系统级指令，独立于 developer。", false},
	{"system", "message", "system", []string{"anthropic_messages"}, "Anthropic 的独立 system 字段。", false},
	{"developer", "message", "developer", []string{"openai_responses"}, "开发者消息或角色，不与 system 合并。", false},
	{"temperature", "sampling", "temperature", []string{"*"}, "采样温度。", false},
	{"top_p", "sampling", "top_p", []string{"*"}, "核采样阈值。", false},
	{"top_k", "sampling", "top_k", []string{"anthropic_messages"}, "Top-K 采样（按模型能力）。", false},
	{"frequency_penalty", "sampling", "frequency_penalty", []string{"openai_chat_completions", "deepseek_chat_completions", "openai_compatible"}, "频率惩罚。", false},
	{"presence_penalty", "sampling", "presence_penalty", []string{"openai_chat_completions", "deepseek_chat_completions", "openai_compatible"}, "存在惩罚。", false},
	{"seed", "sampling", "seed", []string{"openai_chat_completions", "deepseek_chat_completions", "openai_compatible"}, "随机种子（如支持）。", false},
	{"stop", "sampling", "stop", []string{"openai_chat_completions", "deepseek_chat_completions", "anthropic_messages", "openai_compatible"}, "停止序列（如支持）。", false},
	{"max_tokens", "output", "max_tokens", []string{"openai_chat_completions", "anthropic_messages", "deepseek_chat_completions", "openai_compatible"}, "最大输出 Token。", false},
	{"max_output_tokens", "output", "max_output_tokens", []string{"openai_responses", "deepseek_responses"}, "Responses 最大输出 Token。", false},
	{"response_format", "output", "response_format", []string{"openai_chat_completions", "deepseek_chat_completions", "openai_compatible"}, "结构化输出设置。", false},
	{"text.format", "output", "text.format", []string{"openai_responses", "deepseek_responses"}, "Responses 文本格式。", false},
	{"logprobs", "output", "logprobs", []string{"openai_chat_completions", "openai_responses", "openai_compatible"}, "对数概率（如支持）。", false},
	{"reasoning.effort", "reasoning", "reasoning.effort", []string{"openai_responses", "deepseek_responses"}, "Responses 推理强度。", false},
	{"reasoning.summary", "reasoning", "reasoning.summary", []string{"openai_responses", "deepseek_responses"}, "推理摘要策略。", false},
	{"thinking.type", "reasoning", "thinking.type", []string{"anthropic_messages", "deepseek_chat_completions"}, "Anthropic / DeepSeek 的 thinking 开关或模式。", false},
	{"thinking.budget_tokens", "reasoning", "thinking.budget_tokens", []string{"anthropic_messages"}, "Anthropic 手动扩展思考预算（仅支持该模式的模型）。", false},
	{"reasoning_effort", "reasoning", "reasoning_effort", []string{"deepseek_chat_completions", "openai_chat_completions", "openai_compatible"}, "Chat Completions 风格的推理强度（供应商扩展）。", false},
	{"output_config.effort", "reasoning", "reasoning.effort", []string{"anthropic_messages"}, "Anthropic 自适应思考的 effort 配置。", false},
	{"tools", "tools", "tools", []string{"*"}, "工具定义数组。", false},
	{"tool_choice", "tools", "tool_choice", []string{"*"}, "工具选择策略。", false},
	{"parallel_tool_calls", "tools", "parallel_tool_calls", []string{"openai_chat_completions", "openai_responses", "deepseek_responses", "openai_compatible"}, "是否允许并行工具调用（需模型能力）。", false},
	{"max_tool_calls", "tools", "max_tool_calls", []string{"openai_responses", "deepseek_responses"}, "工具调用数量上限（如支持）。", false},
	{"stream", "streaming", "stream", []string{"*"}, "是否启用流式响应。", false},
	{"stream_options", "streaming", "stream_options", []string{"openai_chat_completions", "deepseek_chat_completions", "openai_compatible"}, "流式选项。", false},
	{"image", "multimodal", "content[].image", []string{"*"}, "图像输入内容块。", false},
	{"audio", "multimodal", "content[].audio", []string{"*"}, "音频输入/输出内容块。", false},
	{"video", "multimodal", "content[].video", []string{"*"}, "视频输入内容块（按模型能力）。", false},
	{"file", "multimodal", "content[].file", []string{"*"}, "文件输入内容块。", false},
	{"modalities", "multimodal", "modalities", []string{"openai_chat_completions", "openai_compatible"}, "输出模态（如支持）。", false},
	{"vendor_extensions", "vendor", "vendor_extensions", []string{"*"}, "供应商扩展参数，原样保存在 raw_payload，未知字段不丢失。", false},
	{"model_extensions", "vendor", "model_extensions", []string{"*"}, "模型专属扩展参数，必须经过能力校验后才能发送。", false},
	{"custom_headers", "vendor", "custom_headers", []string{"*"}, "自定义请求头；敏感值不写入模型运行记录。", false},
	{"custom_body", "vendor", "custom_body", []string{"*"}, "自定义请求体扩展；必须保留原始请求。", false},
}

var multimodalTypes = []Descriptor{
	{"image", "Image", "图像输入/输出。导入时解析 base64 或 data URL 并写入 attachments/images。", "media", "attachments/images"},
	{"audio", "Audio", "音频输入/输出。附件信息与 MIME 类型保存在数据库。", "media", "attachments/audio"},
	{"video", "Video", "视频输入/输出。二进制不写入消息 JSON。", "media", "attachments/video"},
	{"file", "File", "文档类输入，如 PDF。", "media", "attachments/documents"},
}

var adapterDescriptors = []AdapterDescriptor{
	{
		ID: "openai_chat_completions", Protocol: "openai_chat_completions", DisplayName: "OpenAI Chat Completions",
		ImportStatus: "implemented", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "messages[] with system/developer/user/assistant/tool roles",
		ContentMapping: []string{"content string -> text", "content[] text/image_url/input_audio/file -> text/image/audio/file", "tool_calls[] -> tool_call", "tool role -> tool_result + tool_calls row", "reasoning_content -> analysis + reasoning_records"},
		Notes:          "导入保留未知字段、原始 usage 与原始请求/响应文件。反向请求转换与模型网关尚未实现。",
	},
	{
		ID: "openai_responses", Protocol: "openai_responses", DisplayName: "OpenAI Responses",
		ImportStatus: "implemented", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "input string or items[], instructions, reasoning{effort,summary}",
		ContentMapping: []string{"message -> role/channel/content", "function_call -> tool_call", "function_call_output -> tool_result", "reasoning summary/content/encrypted_content -> reasoning parts + records", "web_search_call/computer_call/image_generation_call -> canonical items + custom markers", "annotations -> citation parts"},
		Notes:          "保留原始 output items 顺序。反向转换与流式事件适配为后续阶段。",
	},
	{
		ID: "anthropic_messages", Protocol: "anthropic_messages", DisplayName: "Anthropic Messages",
		ImportStatus: "implemented", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "system, messages[], content blocks, thinking, output_config",
		ContentMapping: []string{"text/image/document -> content parts", "tool_use -> tool_call", "tool_result -> role=tool message + tool_result", "thinking/redacted_thinking -> analysis + reasoning_records", "priority: system separated from messages"},
		Notes:          "手动 thinking budget 与 adaptive/output_config 分别解析为独立配置；签名与原始块保留。",
	},
	{
		ID: "deepseek_chat_completions", Protocol: "deepseek_chat_completions", DisplayName: "DeepSeek Chat Completions",
		ImportStatus: "implemented", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "messages[] with thinking{type} and reasoning_effort",
		ContentMapping: []string{"reasoning_content -> analysis + reasoning_records", "tool_calls -> tool_call", "thinking.type enabled/disabled -> reasoning configuration", "prompt_cache_hit_tokens -> cached_tokens"},
		Notes:          "保留 reasoning_content 供多轮工具调用回传；不会生成供应商未返回的推理。",
	},
	{
		ID: "deepseek_responses", Protocol: "deepseek_responses", DisplayName: "DeepSeek Responses",
		ImportStatus: "implemented", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "input items[] with reasoning{effort}",
		ContentMapping: []string{"reasoning item -> analysis + reasoning_records", "function_call/function_call_output -> tool records", "message -> canonical message"},
		Notes:          "复用 Responses item 解析；v1 协议命名与能力以模型目录中的配置为准。",
	},
	{
		ID: "openai_compatible", Protocol: "openai_compatible", DisplayName: "OpenAI Compatible",
		ImportStatus: "implemented", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "messages[] following OpenAI-compatible conventions",
		ContentMapping: []string{"OpenAI-compatible messages -> canonical messages", "unknown content -> custom part"},
		Notes:          "不能假定兼容服务拥有完整 OpenAI 能力；能力需在模型目录逐项验证。",
	},
	{
		ID: "custom", Protocol: "custom", DisplayName: "Custom Protocol",
		ImportStatus: "raw_only", RequestConversion: "not_implemented", StreamConversion: "not_implemented",
		RequestShape:   "arbitrary JSON request/response envelope",
		ContentMapping: []string{"whole request/response preserved as raw files and payloads"},
		Notes:          "自定义协议只做原始保留，不猜测字段语义；后续可通过自定义适配器扩展。",
	},
}
