package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/security"
)

// ---------------------------------------------------------------------------
// Protocols and registries
// ---------------------------------------------------------------------------

func (s *Service) ListProtocols(ctx context.Context) ([]app.Protocol, error) {
	rows := []app.Protocol{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM protocols ORDER BY name`)
	return rows, err
}

func (s *Service) GetProtocol(ctx context.Context, id string) (*app.Protocol, error) {
	var p app.Protocol
	if err := s.DB().GetContext(ctx, &p, `SELECT * FROM protocols WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (s *Service) ListRoles(ctx context.Context) ([]app.Role, error) {
	rows := []app.Role{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM roles ORDER BY built_in DESC, id`)
	return rows, err
}

func (s *Service) ListChannels(ctx context.Context) ([]app.Channel, error) {
	rows := []app.Channel{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM channels ORDER BY sort_order, display_name`)
	return rows, err
}

type ChannelInput struct {
	Name                string       `json:"name"`
	DisplayName         string       `json:"display_name"`
	Description         string       `json:"description"`
	Visibility          string       `json:"visibility"`
	SortOrder           int          `json:"sort_order"`
	RawProviderChannels []string     `json:"raw_provider_channels"`
	Metadata            RawJSONInput `json:"metadata"`
}

func (s *Service) CreateChannel(ctx context.Context, in ChannelInput) (*app.Channel, error) {
	name := strings.TrimSpace(strings.ToLower(in.Name))
	if name == "" {
		return nil, validation("name", "通道名称不能为空")
	}
	if strings.ContainsAny(name, " /\\") {
		return nil, validation("name", "通道名称不能包含空格或斜杠")
	}
	if in.DisplayName == "" {
		in.DisplayName = name
	}
	if in.Visibility == "" {
		in.Visibility = "normal"
	}
	switch in.Visibility {
	case "normal", "collapsed", "hidden":
	default:
		return nil, validation("visibility", "可见性必须为 normal / collapsed / hidden")
	}
	if in.RawProviderChannels == nil {
		in.RawProviderChannels = []string{}
	}
	now := app.Now()
	_, err := s.DB().ExecContext(ctx, `INSERT INTO channels
		(id, name, display_name, description, visibility, sort_order, raw_provider_channels, is_custom, built_in, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?, ?)`,
		name, name, in.DisplayName, in.Description, in.Visibility, in.SortOrder, app.JSONOf(in.RawProviderChannels), in.Metadata.orEmpty(), now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "primary") {
			return nil, validation("name", "通道名称已存在")
		}
		return nil, err
	}
	return s.GetChannel(ctx, name)
}

func (s *Service) GetChannel(ctx context.Context, id string) (*app.Channel, error) {
	var c app.Channel
	if err := s.DB().GetContext(ctx, &c, `SELECT * FROM channels WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

type ChannelUpdate struct {
	DisplayName         *string   `json:"display_name"`
	Description         *string   `json:"description"`
	Visibility          *string   `json:"visibility"`
	SortOrder           *int      `json:"sort_order"`
	RawProviderChannels *[]string `json:"raw_provider_channels"`
}

func (s *Service) UpdateChannel(ctx context.Context, id string, in ChannelUpdate) (*app.Channel, error) {
	c, err := s.GetChannel(ctx, id)
	if err != nil {
		return nil, err
	}
	display := c.DisplayName
	if in.DisplayName != nil {
		display = *in.DisplayName
	}
	desc := c.Description
	if in.Description != nil {
		desc = *in.Description
	}
	visibility := c.Visibility
	if in.Visibility != nil {
		visibility = *in.Visibility
		if visibility != "normal" && visibility != "collapsed" && visibility != "hidden" {
			return nil, validation("visibility", "可见性必须为 normal / collapsed / hidden")
		}
	}
	sortOrder := c.SortOrder
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
	}
	raw := c.RawProviderChannels
	if in.RawProviderChannels != nil {
		raw = app.JSONOf(*in.RawProviderChannels)
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE channels SET display_name = ?, description = ?, visibility = ?, sort_order = ?, raw_provider_channels = ?, updated_at = ? WHERE id = ?`,
		display, desc, visibility, sortOrder, raw, app.Now(), id); err != nil {
		return nil, err
	}
	return s.GetChannel(ctx, id)
}

// ChannelExists checks the channel registry, which includes custom channels.
func (s *Service) ChannelExists(ctx context.Context, name string) bool {
	var n int
	_ = s.DB().GetContext(ctx, &n, `SELECT COUNT(*) FROM channels WHERE name = ? OR id = ?`, name, name)
	return n > 0
}

func (s *Service) RoleExists(ctx context.Context, name string) bool {
	var n int
	_ = s.DB().GetContext(ctx, &n, `SELECT COUNT(*) FROM roles WHERE id = ? OR name = ?`, name, name)
	return n > 0
}

// ---------------------------------------------------------------------------
// Providers
// ---------------------------------------------------------------------------

func (s *Service) ListProviders(ctx context.Context) ([]app.Provider, error) {
	rows := []app.Provider{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM model_providers WHERE deleted_at IS NULL ORDER BY created_at, name`); err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].HasCredential = rows[i].CredentialRef != nil && *rows[i].CredentialRef != ""
		var n int
		_ = s.DB().GetContext(ctx, &n, `SELECT COUNT(*) FROM model_catalog WHERE provider_id = ? AND deleted_at IS NULL`, rows[i].ID)
		rows[i].ModelCount = n
	}
	return rows, nil
}

func (s *Service) GetProvider(ctx context.Context, id string) (*app.Provider, error) {
	var p app.Provider
	if err := s.DB().GetContext(ctx, &p, `SELECT * FROM model_providers WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	p.HasCredential = p.CredentialRef != nil && *p.CredentialRef != ""
	_ = s.DB().GetContext(ctx, &p.ModelCount, `SELECT COUNT(*) FROM model_catalog WHERE provider_id = ? AND deleted_at IS NULL`, id)
	return &p, nil
}

type ProviderInput struct {
	Name               string       `json:"name"`
	BaseURL            string       `json:"base_url"`
	AuthenticationType string       `json:"authentication_type"`
	Enabled            *bool        `json:"enabled"`
	SupportedProtocols []string     `json:"supported_protocols"`
	Metadata           RawJSONInput `json:"metadata"`
	APIKey             string       `json:"api_key,omitempty"`
}

type ProviderUpdate struct {
	Name               *string       `json:"name"`
	BaseURL            *string       `json:"base_url"`
	AuthenticationType *string       `json:"authentication_type"`
	Enabled            *bool         `json:"enabled"`
	SupportedProtocols *[]string     `json:"supported_protocols"`
	Metadata           *RawJSONInput `json:"metadata"`
	APIKey             *string       `json:"api_key"`
	ClearCredential    bool          `json:"clear_credential"`
}

func (s *Service) ensureProtocols(ctx context.Context, protocols []string) error {
	for _, p := range protocols {
		if _, err := s.GetProtocol(ctx, p); err != nil {
			return validation("supported_protocols", "未知协议: "+p)
		}
	}
	return nil
}

func (s *Service) CreateProvider(ctx context.Context, in ProviderInput) (*app.Provider, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, validation("name", "供应商名称不能为空")
	}
	if in.AuthenticationType == "" {
		in.AuthenticationType = "bearer"
	}
	if in.SupportedProtocols == nil {
		in.SupportedProtocols = []string{}
	}
	if err := s.ensureProtocols(ctx, in.SupportedProtocols); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := app.Now()
	id := app.NewID("prov")
	var credentialRef *string
	if strings.TrimSpace(in.APIKey) != "" {
		ref := "provider:" + id + ":api_key"
		if err := security.SetCredential(ref, in.APIKey); err != nil {
			return nil, validation("api_key", "无法写入操作系统凭据存储: "+err.Error())
		}
		credentialRef = &ref
	}
	_, err := s.DB().ExecContext(ctx, `INSERT INTO model_providers
		(id, name, base_url, authentication_type, enabled, supported_protocols, credential_ref, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, name, strings.TrimRight(in.BaseURL, "/"), in.AuthenticationType, enabled, app.JSONOf(in.SupportedProtocols), credentialRef, in.Metadata.orEmpty(), now, now)
	if err != nil {
		if credentialRef != nil {
			_ = security.DeleteCredential(*credentialRef)
		}
		return nil, err
	}
	return s.GetProvider(ctx, id)
}

func (s *Service) UpdateProvider(ctx context.Context, id string, in ProviderUpdate) (*app.Provider, error) {
	p, err := s.GetProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	name := p.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, validation("name", "供应商名称不能为空")
		}
	}
	baseURL := p.BaseURL
	if in.BaseURL != nil {
		baseURL = strings.TrimRight(*in.BaseURL, "/")
	}
	auth := p.AuthenticationType
	if in.AuthenticationType != nil {
		auth = *in.AuthenticationType
	}
	enabled := p.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	protocols := p.SupportedProtocols
	if in.SupportedProtocols != nil {
		if err := s.ensureProtocols(ctx, *in.SupportedProtocols); err != nil {
			return nil, err
		}
		protocols = app.JSONOf(*in.SupportedProtocols)
	}
	metadata := p.Metadata
	if in.Metadata != nil {
		metadata = in.Metadata.orEmpty()
	}
	credentialRef := p.CredentialRef
	if in.ClearCredential && credentialRef != nil {
		_ = security.DeleteCredential(*credentialRef)
		credentialRef = nil
	}
	if in.APIKey != nil && strings.TrimSpace(*in.APIKey) != "" {
		if credentialRef == nil {
			ref := "provider:" + id + ":api_key"
			credentialRef = &ref
		}
		if err := security.SetCredential(*credentialRef, *in.APIKey); err != nil {
			return nil, validation("api_key", "无法写入操作系统凭据存储: "+err.Error())
		}
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE model_providers SET name = ?, base_url = ?, authentication_type = ?, enabled = ?, supported_protocols = ?, credential_ref = ?, metadata = ?, updated_at = ? WHERE id = ?`,
		name, baseURL, auth, enabled, protocols, credentialRef, metadata, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetProvider(ctx, id)
}

func (s *Service) DeleteProvider(ctx context.Context, id string) error {
	if _, err := s.GetProvider(ctx, id); err != nil {
		return err
	}
	_, err := s.DB().ExecContext(ctx, `UPDATE model_providers SET deleted_at = ?, updated_at = ? WHERE id = ?`, app.Now(), app.Now(), id)
	return err
}

// ---------------------------------------------------------------------------
// Models and capabilities
// ---------------------------------------------------------------------------

var canonicalCapabilities = []string{
	"reasoning", "reasoning_effort", "tool_calling", "parallel_tool_calls", "vision",
	"audio_input", "audio_output", "video_input", "streaming", "structured_output",
}

func capabilityStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "supported", "unsupported", "unknown":
		return strings.ToLower(strings.TrimSpace(s))
	}
	return "unknown"
}

type CapabilityInput struct {
	Protocol            string       `json:"protocol"`
	Capability          string       `json:"capability"`
	Status              string       `json:"status"`
	APIVersion          string       `json:"api_version"`
	SupportedParameters []string     `json:"supported_parameters"`
	SupportedValues     []string     `json:"supported_values"`
	DocumentationURL    string       `json:"documentation_url"`
	VerifiedAt          string       `json:"verified_at"`
	TestStatus          string       `json:"test_status"`
	Metadata            RawJSONInput `json:"metadata"`
}

type ModelInput struct {
	ProviderID        string            `json:"provider_id"`
	ModelName         string            `json:"model_name"`
	DisplayName       string            `json:"display_name"`
	Protocols         []string          `json:"protocols"`
	Capabilities      map[string]string `json:"capabilities"`
	CapabilityDetails []CapabilityInput `json:"capability_details"`
	ContextLength     *int              `json:"context_length"`
	MaxOutputTokens   *int              `json:"max_output_tokens"`
	Pricing           RawJSONInput      `json:"pricing"`
	Status            string            `json:"status"`
	Metadata          RawJSONInput      `json:"metadata"`
}

type ModelUpdate struct {
	ProviderID      *string            `json:"provider_id"`
	ModelName       *string            `json:"model_name"`
	DisplayName     *string            `json:"display_name"`
	Protocols       *[]string          `json:"protocols"`
	Capabilities    *map[string]string `json:"capabilities"`
	ContextLength   *int               `json:"context_length"`
	MaxOutputTokens *int               `json:"max_output_tokens"`
	Pricing         *RawJSONInput      `json:"pricing"`
	Status          *string            `json:"status"`
	Metadata        *RawJSONInput      `json:"metadata"`
}

func (s *Service) ListModels(ctx context.Context, providerID string) ([]app.Model, error) {
	rows := []app.Model{}
	query := `SELECT m.*, COALESCE(p.name, '') AS provider_name FROM model_catalog m
		LEFT JOIN model_providers p ON p.id = m.provider_id
		WHERE m.deleted_at IS NULL`
	args := []any{}
	if providerID != "" {
		query += ` AND m.provider_id = ?`
		args = append(args, providerID)
	}
	query += ` ORDER BY m.created_at DESC`
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) GetModel(ctx context.Context, id string) (*app.Model, error) {
	var m app.Model
	err := s.DB().GetContext(ctx, &m, `SELECT m.*, COALESCE(p.name, '') AS provider_name FROM model_catalog m
		LEFT JOIN model_providers p ON p.id = m.provider_id WHERE m.id = ? AND m.deleted_at IS NULL`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

func (s *Service) ListModelCapabilities(ctx context.Context, modelID string) ([]app.ModelCapability, error) {
	rows := []app.ModelCapability{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM model_capabilities WHERE model_id = ? ORDER BY protocol, capability`, modelID); err != nil {
		return nil, err
	}
	return rows, nil
}

func ensureCapabilitySummary(caps map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range canonicalCapabilities {
		out[k] = "unknown"
	}
	for k, v := range caps {
		if strings.TrimSpace(k) == "" {
			continue
		}
		out[k] = capabilityStatus(v)
	}
	return out
}

func (s *Service) insertCapabilities(ctx context.Context, modelID string, protocols []string, summary map[string]string, details []CapabilityInput) error {
	if len(protocols) == 0 {
		protocols = []string{""}
	}
	if _, err := s.DB().ExecContext(ctx, `DELETE FROM model_capabilities WHERE model_id = ?`, modelID); err != nil {
		return err
	}
	now := app.Now()
	seen := map[string]bool{}
	for _, d := range details {
		if d.Capability == "" || d.Protocol == "" {
			continue
		}
		key := d.Protocol + "\x00" + d.Capability
		seen[key] = true
		if _, err := s.DB().ExecContext(ctx, `INSERT INTO model_capabilities
			(id, model_id, protocol, capability, status, api_version, supported_parameters, supported_values, documentation_url, verified_at, test_status, metadata, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?)`,
			app.NewID("cap"), modelID, d.Protocol, d.Capability, capabilityStatus(d.Status), d.APIVersion,
			app.JSONOf(nonNilStrings(d.SupportedParameters)), app.JSONOf(nonNilStrings(d.SupportedValues)),
			d.DocumentationURL, d.VerifiedAt, firstNonEmptyString(d.TestStatus, "untested"), d.Metadata.orEmpty(), now, now); err != nil {
			return err
		}
	}
	for _, protocol := range protocols {
		for _, capName := range canonicalCapabilities {
			key := protocol + "\x00" + capName
			if seen[key] {
				continue
			}
			status := "unknown"
			if v, ok := summary[capName]; ok {
				status = capabilityStatus(v)
			}
			if _, err := s.DB().ExecContext(ctx, `INSERT INTO model_capabilities
				(id, model_id, protocol, capability, status, api_version, supported_parameters, supported_values, documentation_url, verified_at, test_status, metadata, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, NULL, '[]', '[]', NULL, NULL, 'untested', '{}', ?, ?)`,
				app.NewID("cap"), modelID, protocol, capName, status, now, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func validModelStatus(s string) bool { return s == "enabled" || s == "disabled" }

func (s *Service) CreateModel(ctx context.Context, in ModelInput) (*app.Model, error) {
	if strings.TrimSpace(in.ModelName) == "" {
		return nil, validation("model_name", "模型名称不能为空")
	}
	if in.DisplayName == "" {
		in.DisplayName = in.ModelName
	}
	if _, err := s.GetProvider(ctx, in.ProviderID); err != nil {
		return nil, validation("provider_id", "供应商不存在")
	}
	if in.Protocols == nil {
		in.Protocols = []string{}
	}
	if err := s.ensureProtocols(ctx, in.Protocols); err != nil {
		return nil, err
	}
	if in.Status == "" {
		in.Status = "enabled"
	}
	if !validModelStatus(in.Status) {
		return nil, validation("status", "无效的模型状态")
	}
	summary := ensureCapabilitySummary(in.Capabilities)
	now := app.Now()
	id := app.NewID("model")
	_, err := s.DB().ExecContext(ctx, `INSERT INTO model_catalog
		(id, provider_id, model_name, display_name, protocols, capabilities, context_length, max_output_tokens, pricing, status, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.ProviderID, strings.TrimSpace(in.ModelName), in.DisplayName, app.JSONOf(in.Protocols), app.JSONOf(summary),
		in.ContextLength, in.MaxOutputTokens, in.Pricing.orEmpty(), in.Status, in.Metadata.orEmpty(), now, now)
	if err != nil {
		return nil, err
	}
	if err := s.insertCapabilities(ctx, id, in.Protocols, summary, in.CapabilityDetails); err != nil {
		return nil, err
	}
	return s.GetModel(ctx, id)
}

func (s *Service) UpdateModel(ctx context.Context, id string, in ModelUpdate) (*app.Model, error) {
	m, err := s.GetModel(ctx, id)
	if err != nil {
		return nil, err
	}
	providerID := m.ProviderID
	if in.ProviderID != nil {
		if _, err := s.GetProvider(ctx, *in.ProviderID); err != nil {
			return nil, validation("provider_id", "供应商不存在")
		}
		providerID = *in.ProviderID
	}
	modelName := m.ModelName
	if in.ModelName != nil {
		modelName = strings.TrimSpace(*in.ModelName)
		if modelName == "" {
			return nil, validation("model_name", "模型名称不能为空")
		}
	}
	displayName := m.DisplayName
	if in.DisplayName != nil {
		displayName = *in.DisplayName
	}
	protocols := m.Protocols
	if in.Protocols != nil {
		if err := s.ensureProtocols(ctx, *in.Protocols); err != nil {
			return nil, err
		}
		protocols = app.JSONOf(*in.Protocols)
	}
	summary := m.Capabilities
	if in.Capabilities != nil {
		summary = app.JSONOf(ensureCapabilitySummary(*in.Capabilities))
	}
	contextLength := m.ContextLength
	if in.ContextLength != nil {
		contextLength = in.ContextLength
	}
	maxOutput := m.MaxOutputTokens
	if in.MaxOutputTokens != nil {
		maxOutput = in.MaxOutputTokens
	}
	pricing := m.Pricing
	if in.Pricing != nil {
		pricing = in.Pricing.orEmpty()
	}
	status := m.Status
	if in.Status != nil {
		status = *in.Status
		if !validModelStatus(status) {
			return nil, validation("status", "无效的模型状态")
		}
	}
	metadata := m.Metadata
	if in.Metadata != nil {
		metadata = in.Metadata.orEmpty()
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE model_catalog SET provider_id = ?, model_name = ?, display_name = ?, protocols = ?, capabilities = ?, context_length = ?, max_output_tokens = ?, pricing = ?, status = ?, metadata = ?, updated_at = ? WHERE id = ?`,
		providerID, modelName, displayName, protocols, summary, contextLength, maxOutput, pricing, status, metadata, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetModel(ctx, id)
}

func (s *Service) SetModelCapabilities(ctx context.Context, modelID string, details []CapabilityInput) (*app.Model, error) {
	m, err := s.GetModel(ctx, modelID)
	if err != nil {
		return nil, err
	}
	summary := map[string]string{}
	for _, d := range details {
		if d.Capability == "" {
			continue
		}
		summary[d.Capability] = capabilityStatus(d.Status)
	}
	summary = ensureCapabilitySummary(summary)
	var protocols []string
	_ = json.Unmarshal(m.Protocols, &protocols)
	if err := s.insertCapabilities(ctx, modelID, protocols, summary, details); err != nil {
		return nil, err
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE model_catalog SET capabilities = ?, updated_at = ? WHERE id = ?`, app.JSONOf(summary), app.Now(), modelID); err != nil {
		return nil, err
	}
	return s.GetModel(ctx, modelID)
}

func (s *Service) DeleteModel(ctx context.Context, id string) error {
	if _, err := s.GetModel(ctx, id); err != nil {
		return err
	}
	_, err := s.DB().ExecContext(ctx, `UPDATE model_catalog SET deleted_at = ?, updated_at = ? WHERE id = ?`, app.Now(), app.Now(), id)
	return err
}

// ---------------------------------------------------------------------------
// Profiles
// ---------------------------------------------------------------------------

func (s *Service) ListProfiles(ctx context.Context) ([]app.Profile, error) {
	rows := []app.Profile{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM model_profiles WHERE deleted_at IS NULL ORDER BY is_system DESC, name`)
	return rows, err
}

func (s *Service) GetProfile(ctx context.Context, id string) (*app.Profile, error) {
	var p app.Profile
	if err := s.DB().GetContext(ctx, &p, `SELECT * FROM model_profiles WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

type ProfileInput struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Protocol    *string      `json:"protocol"`
	Config      RawJSONInput `json:"config"`
}

func (s *Service) CreateProfile(ctx context.Context, in ProfileInput) (*app.Profile, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, validation("name", "Profile 名称不能为空")
	}
	if in.Protocol != nil && *in.Protocol != "" {
		if _, err := s.GetProtocol(ctx, *in.Protocol); err != nil {
			return nil, validation("protocol", "未知协议")
		}
	}
	now := app.Now()
	id := app.NewID("profile")
	_, err := s.DB().ExecContext(ctx, `INSERT INTO model_profiles
		(id, name, description, protocol, config, is_system, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, '{}', ?, ?)`,
		id, name, in.Description, in.Protocol, in.Config.orEmpty(), now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, validation("name", "Profile 名称已存在")
		}
		return nil, err
	}
	return s.GetProfile(ctx, id)
}

type ProfileUpdate struct {
	Name        *string       `json:"name"`
	Description *string       `json:"description"`
	Protocol    *string       `json:"protocol"`
	Config      *RawJSONInput `json:"config"`
}

func (s *Service) UpdateProfile(ctx context.Context, id string, in ProfileUpdate) (*app.Profile, error) {
	p, err := s.GetProfile(ctx, id)
	if err != nil {
		return nil, err
	}
	name := p.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, validation("name", "Profile 名称不能为空")
		}
	}
	desc := p.Description
	if in.Description != nil {
		desc = *in.Description
	}
	config := p.Config
	if in.Config != nil {
		config = in.Config.orEmpty()
	}
	protocol := p.Protocol
	if in.Protocol != nil {
		if strings.TrimSpace(*in.Protocol) == "" {
			protocol = nil
		} else {
			if _, err := s.GetProtocol(ctx, *in.Protocol); err != nil {
				return nil, validation("protocol", "未知协议")
			}
			protocol = in.Protocol
		}
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE model_profiles SET name = ?, description = ?, protocol = ?, config = ?, updated_at = ? WHERE id = ?`,
		name, desc, protocol, config, app.Now(), id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, validation("name", "Profile 名称已存在")
		}
		return nil, err
	}
	return s.GetProfile(ctx, id)
}

func (s *Service) DuplicateProfile(ctx context.Context, id string) (*app.Profile, error) {
	p, err := s.GetProfile(ctx, id)
	if err != nil {
		return nil, err
	}
	name := p.Name + " Copy"
	for i := 2; i < 100; i++ {
		var n int
		if err := s.DB().GetContext(ctx, &n, `SELECT COUNT(*) FROM model_profiles WHERE name = ? AND deleted_at IS NULL`, name); err != nil {
			return nil, err
		}
		if n == 0 {
			break
		}
		name = p.Name + " Copy " + itoa(i)
	}
	now := app.Now()
	newID := app.NewID("profile")
	_, err = s.DB().ExecContext(ctx, `INSERT INTO model_profiles
		(id, name, description, protocol, config, is_system, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, '{}', ?, ?)`,
		newID, name, p.Description, p.Protocol, p.Config, now, now)
	if err != nil {
		return nil, err
	}
	return s.GetProfile(ctx, newID)
}

func (s *Service) DeleteProfile(ctx context.Context, id string) error {
	p, err := s.GetProfile(ctx, id)
	if err != nil {
		return err
	}
	if p.IsSystem {
		return validation("id", "系统预置 Profile 不能删除，可以复制后修改")
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE model_profiles SET deleted_at = ?, updated_at = ? WHERE id = ?`, app.Now(), app.Now(), id)
	return err
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var digits []byte
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}
