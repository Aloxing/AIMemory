package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"aimemory/internal/app"
	"aimemory/internal/redact"
	"aimemory/internal/security"
	"aimemory/internal/service"
)

const (
	modelProxyKindChat      = "chat"
	modelProxyKindResponses = "responses"

	modelProxyRequestLimit  int64 = 20 << 20
	modelProxyResponseLimit int64 = 64 << 20

	modelProxyProviderHeader = "X-AIMemory-Provider"
	modelProxyProjectHeader  = "X-AIMemory-Project"
	modelProxyTitleHeader    = "X-AIMemory-Title"
)

// modelProxyHTTPClient intentionally has no total timeout: streaming model
// responses can legitimately be long lived. A stalled provider is still
// bounded by the response-header timeout and the caller's request context.
var modelProxyHTTPClient = func() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 120 * time.Second
	return &http.Client{Transport: transport}
}()

type modelProxyError struct {
	status  int
	code    string
	message string
	param   string
	kind    string
}

func (e *modelProxyError) Error() string { return e.message }

func newModelProxyError(status int, code, message, param, kind string) *modelProxyError {
	return &modelProxyError{status: status, code: code, message: message, param: param, kind: kind}
}

func writeOpenAIError(w http.ResponseWriter, status int, code, message, param, kind string) {
	if strings.TrimSpace(kind) == "" {
		kind = "invalid_request_error"
	}
	errObj := map[string]any{"message": message, "type": kind, "code": code}
	if strings.TrimSpace(param) == "" {
		errObj["param"] = nil
	} else {
		errObj["param"] = param
	}
	writeJSON(w, status, map[string]any{"error": errObj})
}

func writeModelProxyError(w http.ResponseWriter, err *modelProxyError) {
	if err == nil {
		return
	}
	writeOpenAIError(w, err.status, err.code, err.message, err.param, err.kind)
}

// modelProxyStatusWriter records the actual status for access logging while
// still letting model streams pass through immediately.
type modelProxyStatusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	capture     bytes.Buffer
}

func (w *modelProxyStatusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *modelProxyStatusWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.capture.Len() < 8192 {
		remaining := 8192 - w.capture.Len()
		if len(p) > remaining {
			_, _ = w.capture.Write(p[:remaining])
		} else {
			_, _ = w.capture.Write(p)
		}
	}
	return w.ResponseWriter.Write(p)
}

func (w *modelProxyStatusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *modelProxyStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// serveModelProxyPath serves /v1 directly so SSE responses are not buffered by
// the native REST middleware. Prompts are still charged against the same
// access-log and data-version machinery.
func (a *Server) serveModelProxyPath(w http.ResponseWriter, r *http.Request, actor security.Actor, keyID *string, start time.Time) {
	sw := &modelProxyStatusWriter{ResponseWriter: w, status: http.StatusOK}
	func() {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("[model-proxy] panic %s %s: %v", r.Method, r.URL.Path, p)
				if !sw.wroteHeader {
					writeOpenAIError(sw, http.StatusInternalServerError, "internal_error", "模型代理内部错误", "", "server_error")
				}
			}
		}()
		a.mux.ServeHTTP(sw, r)
	}()

	elapsed := time.Since(start).Milliseconds()
	errText := ""
	if sw.status >= 400 {
		errText = extractErrorMessage(sw.capture.Bytes())
	}
	logCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	a.svc.RecordAccessLog(logCtx, r.Method, r.URL.Path, sw.status, int(elapsed), actor.Name, keyID, clientIP(r), errText)
	cancel()
	if sw.status < 400 && r.Method == http.MethodPost {
		a.dataVersion.Add(1)
	}
}

func (a *Server) registerModelProxyRoutes() {
	a.mux.HandleFunc("GET /v1/models", a.handleModelProxyModels)
	a.mux.HandleFunc("POST /v1/chat/completions", a.handleModelProxyChat)
	a.mux.HandleFunc("POST /v1/responses", a.handleModelProxyResponses)
	a.mux.HandleFunc("/v1/", a.handleModelProxyNotFound)
}

func (a *Server) handleModelProxyNotFound(w http.ResponseWriter, _ *http.Request) {
	writeOpenAIError(w, http.StatusNotFound, "unknown_endpoint", "未知的模型代理接口", "", "invalid_request_error")
}

func requireModelInvoke(w http.ResponseWriter, r *http.Request) bool {
	if actorOf(r).HasScope("model:invoke") {
		return true
	}
	writeOpenAIError(w, http.StatusForbidden, "missing_scope", "缺少所需权限: model:invoke", "", "invalid_request_error")
	return false
}

func (a *Server) handleModelProxyChat(w http.ResponseWriter, r *http.Request) {
	a.handleModelProxy(w, r, modelProxyKindChat)
}

func (a *Server) handleModelProxyResponses(w http.ResponseWriter, r *http.Request) {
	a.handleModelProxy(w, r, modelProxyKindResponses)
}

type modelProxyCatalog struct {
	providers    []app.Provider
	providerByID map[string]app.Provider
	models       []app.Model
}

func (a *Server) loadModelProxyCatalog(ctx context.Context) (*modelProxyCatalog, error) {
	providers, err := a.svc.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	models, err := a.svc.ListModels(ctx, "")
	if err != nil {
		return nil, err
	}
	catalog := &modelProxyCatalog{
		providers:    providers,
		providerByID: make(map[string]app.Provider, len(providers)),
		models:       models,
	}
	for _, provider := range providers {
		catalog.providerByID[provider.ID] = provider
	}
	return catalog, nil
}

type modelProxyTarget struct {
	Provider      app.Provider
	Model         *app.Model
	Protocol      string
	UpstreamModel string
	UpstreamURL   string
}

type modelProxyCandidate struct {
	provider app.Provider
	model    app.Model
	protocol string
}

func proxyStringList(raw app.RawJSON) []string {
	if len(raw) == 0 {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func proxyProtocolPreferences(kind string) []string {
	if kind == modelProxyKindResponses {
		return []string{"openai_responses", "deepseek_responses"}
	}
	return []string{"openai_chat_completions", "deepseek_chat_completions", "openai_compatible"}
}

func proxySelectProtocol(kind string, providerProtocols, modelProtocols []string) (string, bool) {
	providerSet := make(map[string]bool, len(providerProtocols))
	for _, p := range providerProtocols {
		providerSet[p] = true
	}
	modelSet := make(map[string]bool, len(modelProtocols))
	for _, p := range modelProtocols {
		modelSet[p] = true
	}
	for _, preferred := range proxyProtocolPreferences(kind) {
		if !providerSet[preferred] {
			continue
		}
		if len(modelSet) > 0 && !modelSet[preferred] {
			continue
		}
		return preferred, true
	}
	return "", false
}

func proxyProviderUsable(provider app.Provider) bool {
	return provider.Enabled && strings.TrimSpace(provider.BaseURL) != ""
}

func proxyModelUsable(model app.Model) bool {
	return model.Status != "disabled"
}

func proxyModelMatches(model app.Model, ref string) bool {
	if strings.EqualFold(strings.TrimSpace(model.ID), ref) {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(model.ModelName), ref) {
		return true
	}
	if strings.TrimSpace(model.DisplayName) != "" && strings.EqualFold(strings.TrimSpace(model.DisplayName), ref) {
		return true
	}
	return false
}

func (c *modelProxyCatalog) findProvider(ref string) (app.Provider, *modelProxyError) {
	ref = strings.TrimSpace(ref)
	var matches []app.Provider
	for _, provider := range c.providers {
		if strings.EqualFold(provider.ID, ref) || strings.EqualFold(provider.Name, ref) {
			matches = append(matches, provider)
		}
	}
	if len(matches) == 0 {
		return app.Provider{}, newModelProxyError(http.StatusBadRequest, "unknown_provider", "未找到供应商: "+ref, "model", "invalid_request_error")
	}
	if len(matches) > 1 {
		return app.Provider{}, newModelProxyError(http.StatusBadRequest, "ambiguous_provider", "供应商名称不唯一，请改用供应商 ID: "+ref, "model", "invalid_request_error")
	}
	return matches[0], nil
}

// proxySplitProviderPrefix accepts provider_id/model_name and
// provider_id::model_name. The provider ID is deliberately unambiguous; names
// can be supplied through X-AIMemory-Provider when a client needs them.
func proxySplitProviderPrefix(ref string, providers []app.Provider) (providerID, modelRef string, ok bool) {
	lowerRef := strings.ToLower(ref)
	bestLen := 0
	for _, provider := range providers {
		lowerID := strings.ToLower(provider.ID)
		for _, sep := range []string{"/", "::"} {
			prefix := lowerID + sep
			if !strings.HasPrefix(lowerRef, prefix) {
				continue
			}
			rest := ref[len(prefix):]
			if strings.TrimSpace(rest) == "" {
				continue
			}
			if len(prefix) > bestLen {
				bestLen = len(prefix)
				providerID = provider.ID
				modelRef = rest
				ok = true
			}
		}
	}
	return providerID, modelRef, ok
}

func (a *Server) resolveModelProxyTarget(ctx context.Context, kind, modelRef, providerHint string) (*modelProxyTarget, *modelProxyError) {
	modelRef = strings.TrimSpace(modelRef)
	if modelRef == "" {
		return nil, newModelProxyError(http.StatusBadRequest, "model_required", "请求必须包含非空 model 字段", "model", "invalid_request_error")
	}
	catalog, err := a.loadModelProxyCatalog(ctx)
	if err != nil {
		log.Printf("[model-proxy] load catalog: %v", err)
		return nil, newModelProxyError(http.StatusInternalServerError, "catalog_error", "无法读取模型目录", "model", "server_error")
	}

	var hint *app.Provider
	if strings.TrimSpace(providerHint) != "" {
		provider, perr := catalog.findProvider(providerHint)
		if perr != nil {
			return nil, perr
		}
		hint = &provider
	}
	if providerID, rest, ok := proxySplitProviderPrefix(modelRef, catalog.providers); ok {
		provider, perr := catalog.findProvider(providerID)
		if perr != nil {
			return nil, perr
		}
		if hint != nil && !strings.EqualFold(hint.ID, provider.ID) {
			return nil, newModelProxyError(http.StatusBadRequest, "provider_conflict", "X-AIMemory-Provider 与 model 中的供应商前缀不一致", "model", "invalid_request_error")
		}
		hint = &provider
		modelRef = rest
	}

	var matches []app.Model
	for _, model := range catalog.models {
		if hint != nil && model.ProviderID != hint.ID {
			continue
		}
		if proxyModelMatches(model, modelRef) {
			matches = append(matches, model)
		}
	}

	eligible := make([]modelProxyCandidate, 0, len(matches))
	for _, model := range matches {
		provider, ok := catalog.providerByID[model.ProviderID]
		if !ok || !proxyProviderUsable(provider) || !proxyModelUsable(model) {
			continue
		}
		protocol, ok := proxySelectProtocol(kind, proxyStringList(provider.SupportedProtocols), proxyStringList(model.Protocols))
		if !ok {
			continue
		}
		eligible = append(eligible, modelProxyCandidate{provider: provider, model: model, protocol: protocol})
	}

	if hint == nil {
		if len(matches) == 0 {
			return nil, newModelProxyError(http.StatusNotFound, "model_not_found", "模型未在模型目录中登记: "+modelRef+"。请先在模型中心登记模型，或使用 provider_id/model 指定供应商", "model", "invalid_request_error")
		}
		if len(eligible) == 0 {
			return nil, newModelProxyError(http.StatusBadRequest, "model_unavailable", "模型没有可用于该接口的已启用供应商与协议: "+modelRef, "model", "invalid_request_error")
		}
		if len(eligible) > 1 {
			return nil, newModelProxyError(http.StatusBadRequest, "ambiguous_model", "模型名对应多个可用供应商，请使用 provider_id/model 或 X-AIMemory-Provider 指定供应商", "model", "invalid_request_error")
		}
		return a.buildModelProxyTarget(ctx, eligible[0].provider, &eligible[0].model, eligible[0].protocol, eligible[0].model.ModelName)
	}

	if len(matches) == 0 {
		// An explicit provider can be used before the model is registered in
		// the catalog. This is the direct provider passthrough path.
		if !hint.Enabled {
			return nil, newModelProxyError(http.StatusBadRequest, "provider_disabled", "供应商已停用: "+hint.Name, "model", "invalid_request_error")
		}
		if !proxyProviderUsable(*hint) {
			return nil, newModelProxyError(http.StatusBadRequest, "provider_misconfigured", "供应商未配置有效的 Base URL: "+hint.Name, "model", "invalid_request_error")
		}
		protocol, ok := proxySelectProtocol(kind, proxyStringList(hint.SupportedProtocols), nil)
		if !ok {
			return nil, newModelProxyError(http.StatusBadRequest, "unsupported_protocol", "供应商不支持该接口对应的协议: "+hint.Name, "model", "invalid_request_error")
		}
		return a.buildModelProxyTarget(ctx, *hint, nil, protocol, modelRef)
	}
	if len(eligible) == 0 {
		return nil, newModelProxyError(http.StatusBadRequest, "model_unavailable", "模型在该供应商下不可用或协议不匹配: "+modelRef, "model", "invalid_request_error")
	}
	if len(eligible) > 1 {
		return nil, newModelProxyError(http.StatusBadRequest, "ambiguous_model", "模型在该供应商下匹配到多条模型记录: "+modelRef, "model", "invalid_request_error")
	}
	return a.buildModelProxyTarget(ctx, eligible[0].provider, &eligible[0].model, eligible[0].protocol, eligible[0].model.ModelName)
}

func (a *Server) buildModelProxyTarget(ctx context.Context, provider app.Provider, model *app.Model, protocol, upstreamModel string) (*modelProxyTarget, *modelProxyError) {
	if !provider.Enabled {
		return nil, newModelProxyError(http.StatusBadRequest, "provider_disabled", "供应商已停用: "+provider.Name, "model", "invalid_request_error")
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		return nil, newModelProxyError(http.StatusBadRequest, "provider_misconfigured", "供应商未配置 Base URL: "+provider.Name, "model", "invalid_request_error")
	}
	protocolInfo, err := a.svc.GetProtocol(ctx, protocol)
	if err != nil || !protocolInfo.Enabled {
		return nil, newModelProxyError(http.StatusBadRequest, "unsupported_protocol", "协议未启用或不存在: "+protocol, "model", "invalid_request_error")
	}
	endpoint := ""
	if protocolInfo.Endpoint != nil {
		endpoint = strings.TrimSpace(*protocolInfo.Endpoint)
	}
	if endpoint == "" {
		return nil, newModelProxyError(http.StatusBadRequest, "unsupported_protocol", "协议没有可用的转发端点: "+protocol, "model", "invalid_request_error")
	}
	upstreamURL, err := joinModelProxyURL(provider.BaseURL, endpoint)
	if err != nil {
		return nil, newModelProxyError(http.StatusBadRequest, "provider_misconfigured", "供应商 Base URL 无效: "+provider.Name, "model", "invalid_request_error")
	}
	if strings.TrimSpace(upstreamModel) == "" {
		return nil, newModelProxyError(http.StatusBadRequest, "model_required", "模型名不能为空", "model", "invalid_request_error")
	}
	return &modelProxyTarget{Provider: provider, Model: model, Protocol: protocol, UpstreamModel: upstreamModel, UpstreamURL: upstreamURL}, nil
}

func joinModelProxyURL(baseURL, endpoint string) (string, error) {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", fmt.Errorf("invalid provider base_url")
	}
	endpoint = strings.TrimSpace(endpoint)
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint, nil
	}
	if endpoint == "" {
		return "", fmt.Errorf("empty protocol endpoint")
	}
	basePath := strings.TrimRight(base.Path, "/")
	endpointPath := "/" + strings.TrimLeft(endpoint, "/")
	switch {
	case basePath != "" && strings.HasSuffix(basePath, endpointPath):
		base.Path = basePath
	case strings.HasSuffix(basePath, "/v1") && strings.HasPrefix(endpointPath, "/v1/"):
		base.Path = basePath + strings.TrimPrefix(endpointPath, "/v1")
	case basePath == "":
		base.Path = endpointPath
	default:
		base.Path = basePath + endpointPath
	}
	base.RawQuery = ""
	return base.String(), nil
}

func (a *Server) handleModelProxyModels(w http.ResponseWriter, r *http.Request) {
	if !requireModelInvoke(w, r) {
		return
	}
	catalog, err := a.loadModelProxyCatalog(r.Context())
	if err != nil {
		log.Printf("[model-proxy] load models: %v", err)
		writeOpenAIError(w, http.StatusInternalServerError, "catalog_error", "无法读取模型目录", "", "server_error")
		return
	}
	type listEntry struct {
		model     app.Model
		provider  app.Provider
		protocols []string
	}
	entries := []listEntry{}
	nameCount := map[string]int{}
	for _, model := range catalog.models {
		provider, ok := catalog.providerByID[model.ProviderID]
		if !ok || !proxyProviderUsable(provider) || !proxyModelUsable(model) {
			continue
		}
		protocols := []string{}
		if protocol, ok := proxySelectProtocol(modelProxyKindChat, proxyStringList(provider.SupportedProtocols), proxyStringList(model.Protocols)); ok {
			protocols = append(protocols, protocol)
		}
		if protocol, ok := proxySelectProtocol(modelProxyKindResponses, proxyStringList(provider.SupportedProtocols), proxyStringList(model.Protocols)); ok {
			protocols = append(protocols, protocol)
		}
		if len(protocols) == 0 {
			continue
		}
		entries = append(entries, listEntry{model: model, provider: provider, protocols: protocols})
		nameCount[strings.ToLower(model.ModelName)]++
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].model.ModelName == entries[j].model.ModelName {
			return entries[i].provider.ID < entries[j].provider.ID
		}
		return entries[i].model.ModelName < entries[j].model.ModelName
	})
	data := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		id := entry.model.ModelName
		if nameCount[strings.ToLower(entry.model.ModelName)] > 1 {
			id = entry.provider.ID + "/" + entry.model.ModelName
		}
		created := int64(0)
		if parsed, err := time.Parse(time.RFC3339Nano, entry.model.CreatedAt); err == nil {
			created = parsed.Unix()
		}
		data = append(data, map[string]any{
			"id": id, "object": "model", "created": created, "owned_by": entry.provider.Name,
			"provider_id": entry.provider.ID, "protocols": entry.protocols,
			"context_length": entry.model.ContextLength, "max_output_tokens": entry.model.MaxOutputTokens,
			"capabilities": modelProxyCapabilityMap(entry.model.Capabilities),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func modelProxyCapabilityMap(raw app.RawJSON) map[string]string {
	capabilities := map[string]string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &capabilities)
	}
	return capabilities
}

func readModelProxyRequest(w http.ResponseWriter, r *http.Request) (map[string]any, *modelProxyError) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, modelProxyRequestLimit))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, newModelProxyError(http.StatusRequestEntityTooLarge, "request_too_large", "请求体过大", "", "invalid_request_error")
		}
		return nil, newModelProxyError(http.StatusBadRequest, "invalid_request", "无法读取请求体", "", "invalid_request_error")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, newModelProxyError(http.StatusBadRequest, "invalid_request", "请求体不能为空", "", "invalid_request_error")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var payload map[string]any
	if err := decoder.Decode(&payload); err != nil || payload == nil {
		return nil, newModelProxyError(http.StatusBadRequest, "invalid_json", "请求体不是合法的 JSON 对象", "", "invalid_request_error")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, newModelProxyError(http.StatusBadRequest, "invalid_json", "请求体包含多余的 JSON 数据", "", "invalid_request_error")
	}
	return payload, nil
}

func (a *Server) resolveModelProxyProject(ctx context.Context, r *http.Request, actor security.Actor) (string, *modelProxyError) {
	if explicit := strings.TrimSpace(r.Header.Get(modelProxyProjectHeader)); explicit != "" {
		if !actor.CanProject(explicit) {
			return "", newModelProxyError(http.StatusForbidden, "project_forbidden", "当前 API Key 无权访问该项目", modelProxyProjectHeader, "invalid_request_error")
		}
		if _, err := a.svc.GetProject(ctx, explicit); err != nil {
			return "", newModelProxyError(http.StatusNotFound, "project_not_found", "项目不存在", modelProxyProjectHeader, "invalid_request_error")
		}
		return explicit, nil
	}
	if !actor.IsService && len(actor.ProjectIDs) == 1 {
		projectID := strings.TrimSpace(actor.ProjectIDs[0])
		if projectID != "" && projectID != "*" {
			if _, err := a.svc.GetProject(ctx, projectID); err == nil {
				return projectID, nil
			}
		}
	}
	return "", nil
}

func (a *Server) modelProxyCredential(provider app.Provider) (string, *modelProxyError) {
	if provider.CredentialRef == nil || strings.TrimSpace(*provider.CredentialRef) == "" {
		return "", nil
	}
	secret, err := security.GetCredential(strings.TrimSpace(*provider.CredentialRef))
	if err != nil {
		log.Printf("[model-proxy] read credential for provider %s: %v", provider.ID, err)
		return "", newModelProxyError(http.StatusBadGateway, "provider_credentials_unavailable", "无法读取供应商凭据: "+provider.Name, "", "upstream_error")
	}
	return secret, nil
}

func applyModelProxyProviderAuth(req *http.Request, provider app.Provider, secret string) {
	if strings.TrimSpace(secret) == "" {
		return
	}
	switch strings.ToLower(strings.TrimSpace(provider.AuthenticationType)) {
	case "x-api-key":
		req.Header.Set("x-api-key", secret)
	case "x-goog-api-key":
		req.Header.Set("x-goog-api-key", secret)
	default:
		req.Header.Set("Authorization", "Bearer "+secret)
	}
}

func copyModelProxyClientHeaders(dst, src *http.Request) {
	for _, name := range []string{"OpenAI-Organization", "OpenAI-Project", "OpenAI-Beta"} {
		if value := strings.TrimSpace(src.Header.Get(name)); value != "" {
			dst.Header.Set(name, value)
		}
	}
}

func (a *Server) handleModelProxy(w http.ResponseWriter, r *http.Request, kind string) {
	if !requireModelInvoke(w, r) {
		return
	}
	payload, rerr := readModelProxyRequest(w, r)
	if rerr != nil {
		writeModelProxyError(w, rerr)
		return
	}
	modelRef, ok := payload["model"].(string)
	if !ok || strings.TrimSpace(modelRef) == "" {
		writeModelProxyError(w, newModelProxyError(http.StatusBadRequest, "model_required", "请求必须包含非空 model 字段", "model", "invalid_request_error"))
		return
	}
	stream := false
	if raw, ok := payload["stream"]; ok {
		value, ok := raw.(bool)
		if !ok {
			writeModelProxyError(w, newModelProxyError(http.StatusBadRequest, "invalid_request", "stream 字段必须是布尔值", "stream", "invalid_request_error"))
			return
		}
		stream = value
	}
	target, perr := a.resolveModelProxyTarget(r.Context(), kind, modelRef, r.Header.Get(modelProxyProviderHeader))
	if perr != nil {
		writeModelProxyError(w, perr)
		return
	}
	projectID, perr := a.resolveModelProxyProject(r.Context(), r, actorOf(r))
	if perr != nil {
		writeModelProxyError(w, perr)
		return
	}
	title := strings.TrimSpace(r.Header.Get(modelProxyTitleHeader))
	if title == "" {
		title = "模型代理 · " + target.UpstreamModel + " · " + time.Now().Format("2006-01-02 15:04:05")
	}
	title = truncateModelProxyTitle(title)

	upstreamFields := make(map[string]any, len(payload))
	for key, value := range payload {
		upstreamFields[key] = value
	}
	upstreamFields["model"] = target.UpstreamModel
	controls, cerr := applyModelProxyRequestControls(kind, upstreamFields, r, target)
	if cerr != nil {
		writeModelProxyError(w, cerr)
		return
	}
	if controls.contextLength > 0 {
		w.Header().Set(modelProxyContextLengthHeader, fmt.Sprintf("%d", controls.contextLength))
		w.Header().Set(modelProxyContextEstimatedHeader, fmt.Sprintf("%d", controls.contextEstimate))
		w.Header().Set(modelProxyContextTruncatedHeader, fmt.Sprintf("%t", controls.contextTruncated))
	}
	if controls.reasoningEffort != "" {
		w.Header().Set(modelProxyReasoningEffortHeader, controls.reasoningEffort)
	}
	upstreamBody, err := json.Marshal(upstreamFields)
	if err != nil {
		writeModelProxyError(w, newModelProxyError(http.StatusBadRequest, "invalid_request", "无法编码上游请求", "", "invalid_request_error"))
		return
	}
	secret, perr := a.modelProxyCredential(target.Provider)
	if perr != nil {
		writeModelProxyError(w, perr)
		return
	}
	upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target.UpstreamURL, bytes.NewReader(upstreamBody))
	if err != nil {
		writeModelProxyError(w, newModelProxyError(http.StatusBadRequest, "provider_misconfigured", "无法创建上游请求", "", "invalid_request_error"))
		return
	}
	upstreamReq.Header.Set("Content-Type", "application/json")
	upstreamReq.Header.Set("User-Agent", "AIMemory-ModelProxy/1.0")
	if stream {
		upstreamReq.Header.Set("Accept", "text/event-stream")
	} else {
		upstreamReq.Header.Set("Accept", "application/json")
	}
	applyModelProxyProviderAuth(upstreamReq, target.Provider, secret)
	copyModelProxyClientHeaders(upstreamReq, r)

	started := time.Now()
	upstreamResp, err := modelProxyHTTPClient.Do(upstreamReq)
	if err != nil {
		log.Printf("[model-proxy] upstream request to provider %s failed: %v", target.Provider.ID, err)
		writeModelProxyError(w, newModelProxyError(http.StatusBadGateway, "provider_unreachable", "无法连接上游供应商: "+target.Provider.Name, "", "upstream_error"))
		return
	}
	defer upstreamResp.Body.Close()

	if stream && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 &&
		modelProxyMediaType(upstreamResp.Header.Get("Content-Type")) == "text/event-stream" {
		a.handleModelProxyStream(w, r, upstreamResp, kind, target, upstreamFields, projectID, title, started, actorOf(r).HasScope("reasoning:read"))
		return
	}
	a.handleModelProxyBufferedResponse(w, r, upstreamResp, target, upstreamFields, projectID, title, started, actorOf(r).HasScope("reasoning:read"))
}

func truncateModelProxyTitle(title string) string {
	runes := []rune(strings.TrimSpace(title))
	if len(runes) <= 180 {
		return string(runes)
	}
	return string(runes[:180]) + "…"
}

func copyModelProxyResponseHeaders(dst http.Header, src http.Header) {
	if contentType := strings.TrimSpace(src.Get("Content-Type")); contentType != "" {
		dst.Set("Content-Type", contentType)
	}
	for _, name := range []string{"X-Request-Id", "Retry-After", "OpenAI-Processing-Ms"} {
		if value := strings.TrimSpace(src.Get(name)); value != "" {
			dst.Set(name, value)
		}
	}
}

func (a *Server) handleModelProxyBufferedResponse(w http.ResponseWriter, r *http.Request, upstreamResp *http.Response, target *modelProxyTarget,
	upstreamFields map[string]any, projectID, title string, started time.Time, hasReasoningScope bool) {
	body, err := io.ReadAll(io.LimitReader(upstreamResp.Body, modelProxyResponseLimit+1))
	if err != nil {
		writeModelProxyError(w, newModelProxyError(http.StatusBadGateway, "provider_response_error", "读取上游响应失败", "", "upstream_error"))
		return
	}
	if int64(len(body)) > modelProxyResponseLimit {
		writeModelProxyError(w, newModelProxyError(http.StatusBadGateway, "provider_response_too_large", "上游响应超过 64 MiB 上限", "", "upstream_error"))
		return
	}
	var responseObject map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&responseObject); err != nil {
		responseObject = nil
	}
	clientBody := body
	if responseObject != nil {
		a.recordModelProxyCall(r.Context(), target, upstreamFields, responseObject, nil, projectID, title, started)
		if !hasReasoningScope {
			if cleaned, err := json.Marshal(redact.Value(responseObject)); err == nil {
				clientBody = cleaned
			}
		}
	}
	copyModelProxyResponseHeaders(w.Header(), upstreamResp.Header)
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(upstreamResp.StatusCode)
	_, _ = w.Write(clientBody)
}

func (a *Server) recordModelProxyCall(ctx context.Context, target *modelProxyTarget, requestFields, responseObject map[string]any,
	streamEvents []any, projectID, title string, started time.Time) {
	if responseObject == nil {
		return
	}
	envelope := map[string]any{
		"format":      target.Protocol,
		"provider_id": target.Provider.ID,
		"request":     requestFields,
		"response":    responseObject,
		"latency_ms":  time.Since(started).Milliseconds(),
	}
	if len(streamEvents) > 0 {
		envelope["stream_events"] = streamEvents
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		log.Printf("[model-proxy] encode record for provider %s: %v", target.Provider.ID, err)
		return
	}
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	metadata := map[string]any{"origin": "model_proxy"}
	if actor, ok := security.ActorFromContext(ctx); ok {
		if actor.Kind != "" {
			metadata["api_key_kind"] = actor.Kind
		}
		if actor.ID != "" {
			metadata["api_key_id"] = actor.ID
		}
		if actor.Name != "" {
			metadata["api_key_name"] = actor.Name
		}
	}
	if _, _, err := a.svc.ImportConversationWithOptions(recordCtx, projectID, title, target.Protocol, data, service.ImportConversationOptions{
		Metadata:        metadata,
		DropAttachments: true,
	}); err != nil {
		log.Printf("[model-proxy] record call for provider %s/model %s: %v", target.Provider.ID, target.UpstreamModel, err)
	}
}
