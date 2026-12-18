// Package contextbuild assembles bounded, source-traceable project context for
// external AI clients. It never includes provider reasoning content: reasoning
// is restricted data and is always filtered out by design.
package contextbuild

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"aimemory/internal/app"
)

const (
	DefaultMaxTokens = 12000
)

type Input struct {
	ProjectID string   `json:"project_id"`
	Task      string   `json:"task"`
	Include   []string `json:"include"`
	Exclude   []string `json:"exclude"`
	MaxTokens int      `json:"max_tokens"`
}

type Source struct {
	Type           string   `json:"type"`
	ID             string   `json:"id,omitempty"`
	Title          string   `json:"title,omitempty"`
	Category       string   `json:"category,omitempty"`
	Status         string   `json:"status,omitempty"`
	ConversationID string   `json:"conversation_id,omitempty"`
	MessageIDs     []string `json:"message_ids,omitempty"`
}

type Result struct {
	ProjectID     string            `json:"project_id"`
	Task          string            `json:"task"`
	Context       map[string]string `json:"context"`
	Sources       []Source          `json:"sources"`
	TokenEstimate int               `json:"token_estimate"`
	MaxTokens     int               `json:"max_tokens"`
	Include       []string          `json:"include"`
	Exclude       []string          `json:"exclude"`
	Markdown      string            `json:"markdown"`
	Warnings      []string          `json:"warnings"`
}

type section struct {
	Key      string
	Label    string
	Priority int
	Content  string
	Sources  []Source
}

var sectionDefs = []struct {
	Include string
	Key     string
	Label   string
	Pri     int
}{
	{"project_overview", "overview", "项目概览", 0},
	{"decisions", "decisions", "技术决策", 1},
	{"architecture", "architecture", "架构", 2},
	{"database", "database", "数据库", 3},
	{"api", "api", "API 设计", 4},
	{"requirements", "requirements", "需求", 5},
	{"constraints", "constraints", "约束", 6},
	{"related_knowledge", "related_knowledge", "相关知识", 7},
	{"related_conversations", "related_conversations", "历史对话", 8},
	{"documents", "documents", "项目文档", 9},
	{"tasks", "tasks", "任务与进度", 10},
}

var defaultInclude = []string{"project_overview", "architecture", "database", "decisions", "related_knowledge", "related_conversations"}

// EstimateTokens is a deterministic local heuristic: CJK characters count as
// roughly one token and other runes as roughly four per token. It is used for
// budgeting and preview, not billed as provider tokenizer output.
func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	cjk, other := 0, 0
	for _, r := range s {
		if r > unicode.MaxASCII {
			cjk++
		} else {
			other++
		}
	}
	tokens := cjk + (other+3)/4
	if tokens == 0 && len(s) > 0 {
		tokens = 1
	}
	return tokens
}

func truncateToTokens(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if EstimateTokens(s) <= max {
		return s
	}
	const marker = "\n…（已按 Token 预算截断）"
	markerTokens := EstimateTokens(marker)
	limit := max - markerTokens
	if limit <= 0 {
		limit = max
	}
	runes := []rune(s)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if EstimateTokens(string(runes[:mid])) <= limit {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	out := string(runes[:lo])
	if limit == max {
		return out
	}
	return out + marker
}

func Assemble(ctx context.Context, db *sqlx.DB, in Input) (*Result, error) {
	if strings.TrimSpace(in.ProjectID) == "" {
		return nil, fmt.Errorf("project_id is required")
	}
	var project app.Project
	if err := db.GetContext(ctx, &project, `SELECT * FROM projects WHERE id = ? AND deleted_at IS NULL`, in.ProjectID); err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	if in.MaxTokens <= 0 {
		in.MaxTokens = DefaultMaxTokens
	}
	include := cleanList(in.Include)
	if len(include) == 0 {
		include = append([]string{}, defaultInclude...)
	}
	exclude := cleanList(in.Exclude)
	incSet := map[string]bool{}
	for _, v := range include {
		incSet[v] = true
	}
	excSet := map[string]bool{}
	for _, v := range exclude {
		excSet[v] = true
	}
	result := &Result{
		ProjectID: in.ProjectID, Task: in.Task, Context: map[string]string{},
		MaxTokens: in.MaxTokens, Include: include, Exclude: exclude, Warnings: []string{},
	}
	// Reasoning is never part of assembled context, regardless of include.
	if incSet["restricted_reasoning"] {
		result.Warnings = append(result.Warnings, "restricted_reasoning 不能作为上下文内容，已忽略该 include 项")
		incSet["restricted_reasoning"] = false
	}
	for _, v := range include {
		if !knownInclude(v) {
			result.Warnings = append(result.Warnings, "未知的 include 项已忽略: "+v)
		}
	}

	keywords := ExtractKeywords(in.Task)
	usedKnowledge := map[string]bool{}
	var sections []section

	for _, def := range sectionDefs {
		if !incSet[def.Include] || excSet[def.Include] {
			continue
		}
		var sec *section
		var err error
		switch def.Include {
		case "project_overview":
			sec = buildOverview(project, &result.Sources)
		case "decisions":
			sec, err = buildDecisions(ctx, db, &project, &result.Sources, &result.Warnings)
		case "architecture":
			sec, err = buildKnowledgeCategory(ctx, db, &project, "architecture", "架构", def, &result.Sources, usedKnowledge)
		case "database":
			sec, err = buildKnowledgeCategory(ctx, db, &project, "database", "数据库", def, &result.Sources, usedKnowledge)
		case "api":
			sec, err = buildKnowledgeCategory(ctx, db, &project, "api", "API 设计", def, &result.Sources, usedKnowledge)
		case "requirements":
			sec, err = buildKnowledgeCategory(ctx, db, &project, "requirement", "需求", def, &result.Sources, usedKnowledge)
		case "constraints":
			sec, err = buildKnowledgeCategory(ctx, db, &project, "constraint", "约束", def, &result.Sources, usedKnowledge)
		case "related_knowledge":
			sec, err = buildRelatedKnowledge(ctx, db, &project, keywords, def, &result.Sources, usedKnowledge)
		case "related_conversations":
			sec, err = buildRelatedConversations(ctx, db, &project, keywords, def, &result.Sources)
		case "documents":
			sec, err = buildDocuments(ctx, db, &project, def, &result.Sources)
		case "tasks":
			sec, err = buildTasks(ctx, db, &project, def, &result.Sources)
		}
		if err != nil {
			return nil, err
		}
		if sec != nil && strings.TrimSpace(sec.Content) != "" {
			sections = append(sections, *sec)
		}
	}
	// Deterministic order by priority.
	sort.SliceStable(sections, func(i, j int) bool { return sections[i].Priority < sections[j].Priority })

	header := "# 项目上下文：" + project.Name + "\n\n"
	if strings.TrimSpace(in.Task) != "" {
		header += "**任务**：" + strings.TrimSpace(in.Task) + "\n\n"
	}
	header += "> 说明：本上下文不包含模型推理过程与受限推理状态。\n\n"
	// Reserve a small margin for rounding between per-block estimates.
	reserve := EstimateTokens(header) + 8
	remaining := in.MaxTokens - reserve
	var md strings.Builder
	md.WriteString(header)
	for _, sec := range sections {
		prefix := "## " + sec.Label + "\n\n"
		prefixTokens := EstimateTokens(prefix)
		if remaining <= prefixTokens+8 {
			continue
		}
		content := sec.Content
		block := prefix + content + "\n\n"
		need := EstimateTokens(block)
		if need > remaining {
			content = truncateToTokens(content, remaining-prefixTokens)
			block = prefix + content + "\n\n"
			need = EstimateTokens(block)
			if strings.TrimSpace(content) == "" {
				continue
			}
		}
		md.WriteString(block)
		result.Context[sec.Key] = content
		remaining -= need
	}
	result.Markdown = strings.TrimSpace(md.String())
	result.TokenEstimate = EstimateTokens(result.Markdown)
	if result.TokenEstimate > in.MaxTokens {
		// Keep the hard budget guarantee even if additive estimator rounding
		// drifted upward.
		result.Markdown = truncateToTokens(result.Markdown, in.MaxTokens)
		result.TokenEstimate = EstimateTokens(result.Markdown)
	}
	if result.Sources == nil {
		result.Sources = []Source{}
	}
	return result, nil
}

func cleanList(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func knownInclude(v string) bool {
	for _, d := range sectionDefs {
		if d.Include == v {
			return true
		}
	}
	return v == "restricted_reasoning"
}

func keywordSource(t, id, title, category, status string) Source {
	return Source{Type: t, ID: id, Title: title, Category: category, Status: status}
}

func buildOverview(p app.Project, sources *[]Source) *section {
	var stack []string
	_ = app.RawJSONUnmarshal(p.TechStack, &stack)
	var tags []string
	_ = app.RawJSONUnmarshal(p.Tags, &tags)
	var b strings.Builder
	b.WriteString("- 项目 ID: `" + p.ID + "`\n")
	b.WriteString("- 名称: " + p.Name + "\n")
	b.WriteString("- 状态: " + p.Status + "\n")
	if strings.TrimSpace(p.Description) != "" {
		b.WriteString("- 描述: " + strings.TrimSpace(p.Description) + "\n")
	}
	if len(stack) > 0 {
		b.WriteString("- 技术栈: " + strings.Join(stack, ", ") + "\n")
	}
	if len(tags) > 0 {
		b.WriteString("- 标签: " + strings.Join(tags, ", ") + "\n")
	}
	if p.Metadata.JSON() != nil {
		if goal, ok := p.Metadata.JSON()["goal"].(string); ok && goal != "" {
			b.WriteString("- 目标: " + goal + "\n")
		}
	}
	*sources = append(*sources, Source{Type: "project", ID: p.ID, Title: p.Name, Status: p.Status})
	return &section{Key: "overview", Label: "项目概览", Priority: 0, Content: strings.TrimSpace(b.String())}
}

func buildKnowledgeCategory(ctx context.Context, db *sqlx.DB, project *app.Project, category, label string, def struct {
	Include string
	Key     string
	Label   string
	Pri     int
}, sources *[]Source, used map[string]bool) (*section, error) {
	rows := []app.KnowledgeNode{}
	if err := db.SelectContext(ctx, &rows, `SELECT * FROM knowledge_nodes
		WHERE project_id = ? AND category = ? AND status = 'active' AND deleted_at IS NULL
		ORDER BY updated_at DESC LIMIT 40`, project.ID, category); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for _, k := range rows {
		used[k.ID] = true
		b.WriteString("### " + k.Title + "\n")
		b.WriteString(fmt.Sprintf("- 分类: %s · 状态: %s · 版本: v%d\n", k.Category, k.Status, k.Version))
		b.WriteString(strings.TrimSpace(k.Content) + "\n\n")
		*sources = append(*sources, keywordSource("knowledge", k.ID, k.Title, k.Category, k.Status))
	}
	return &section{Key: def.Key, Label: label, Priority: def.Pri, Content: strings.TrimSpace(b.String())}, nil
}

func buildDecisions(ctx context.Context, db *sqlx.DB, project *app.Project, sources *[]Source, warnings *[]string) (*section, error) {
	rows := []app.ProjectDecision{}
	if err := db.SelectContext(ctx, &rows, `SELECT * FROM project_decisions
		WHERE project_id = ? AND status = 'accepted' AND deleted_at IS NULL
		ORDER BY decided_at DESC, updated_at DESC LIMIT 30`, project.ID); err != nil {
		return nil, err
	}
	kn := []app.KnowledgeNode{}
	if err := db.SelectContext(ctx, &kn, `SELECT * FROM knowledge_nodes
		WHERE project_id = ? AND category = 'decision' AND status = 'active' AND deleted_at IS NULL
		ORDER BY updated_at DESC LIMIT 20`, project.ID); err != nil {
		return nil, err
	}
	if len(rows) == 0 && len(kn) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for _, d := range rows {
		b.WriteString("### " + d.Title + "\n")
		b.WriteString("- 状态: accepted\n")
		if d.DecidedAt != nil && *d.DecidedAt != "" {
			b.WriteString("- 决策时间: " + *d.DecidedAt + "\n")
		}
		b.WriteString(strings.TrimSpace(d.Content) + "\n\n")
		*sources = append(*sources, Source{Type: "decision", ID: d.ID, Title: d.Title, Status: d.Status})
	}
	for _, k := range kn {
		b.WriteString("### " + k.Title + "（知识节点）\n")
		b.WriteString("- 分类: decision · 状态: " + k.Status + "\n")
		b.WriteString(strings.TrimSpace(k.Content) + "\n\n")
		*sources = append(*sources, keywordSource("knowledge", k.ID, k.Title, k.Category, k.Status))
	}
	return &section{Key: "decisions", Label: "技术决策", Priority: 1, Content: strings.TrimSpace(b.String())}, nil
}

func buildRelatedKnowledge(ctx context.Context, db *sqlx.DB, project *app.Project, keywords []string, def struct {
	Include string
	Key     string
	Label   string
	Pri     int
}, sources *[]Source, used map[string]bool) (*section, error) {
	query := `SELECT * FROM knowledge_nodes WHERE project_id = ? AND status = 'active' AND deleted_at IS NULL`
	args := []any{project.ID}
	if len(keywords) > 0 {
		var clauses []string
		for _, kw := range keywords {
			clauses = append(clauses, "(title LIKE ? OR content LIKE ?)")
			like := "%" + kw + "%"
			args = append(args, like, like)
		}
		query += " AND (" + strings.Join(clauses, " OR ") + ")"
	}
	query += " ORDER BY updated_at DESC LIMIT 30"
	rows := []app.KnowledgeNode{}
	if err := db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	if len(rows) == 0 && len(keywords) > 0 {
		// If no keyword hits, still return active knowledge so the calling AI
		// can decide relevance, while keeping the task terms out of the query.
		if err := db.SelectContext(ctx, &rows, `SELECT * FROM knowledge_nodes WHERE project_id = ? AND status = 'active' AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 12`, project.ID); err != nil {
			return nil, err
		}
	}
	var picked []app.KnowledgeNode
	for _, k := range rows {
		if used[k.ID] {
			continue
		}
		picked = append(picked, k)
		if len(picked) >= 12 {
			break
		}
	}
	if len(picked) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for _, k := range picked {
		b.WriteString("### " + k.Title + "\n")
		b.WriteString(fmt.Sprintf("- 分类: %s · 状态: %s · 版本: v%d\n", k.Category, k.Status, k.Version))
		b.WriteString(strings.TrimSpace(k.Content) + "\n\n")
		*sources = append(*sources, keywordSource("knowledge", k.ID, k.Title, k.Category, k.Status))
	}
	return &section{Key: def.Key, Label: def.Label, Priority: def.Pri, Content: strings.TrimSpace(b.String())}, nil
}

type conversationHit struct {
	ConversationID string `db:"conversation_id"`
	Title          string `db:"title"`
	MessageID      string `db:"message_id"`
	Role           string `db:"role"`
	Channel        string `db:"channel"`
	Content        string `db:"content"`
	CreatedAt      string `db:"created_at"`
}

func buildRelatedConversations(ctx context.Context, db *sqlx.DB, project *app.Project, keywords []string, def struct {
	Include string
	Key     string
	Label   string
	Pri     int
}, sources *[]Source) (*section, error) {
	if len(keywords) == 0 {
		return nil, nil
	}
	query := `SELECT m.id AS message_id, m.conversation_id AS conversation_id, m.role AS role, m.channel AS channel,
		m.created_at AS created_at, messages_fts.content AS content, c.title AS title
		FROM messages_fts
		JOIN messages m ON m.id = messages_fts.message_id
		JOIN conversations c ON c.id = m.conversation_id
		WHERE c.project_id = ? AND c.deleted_at IS NULL AND m.deleted_at IS NULL
		AND m.role IN ('user', 'assistant') AND m.channel = 'final'`
	args := []any{project.ID}
	var ftsTerms []string
	for _, kw := range keywords {
		if utf8.RuneCountInString(kw) >= 3 {
			ftsTerms = append(ftsTerms, `"`+strings.ReplaceAll(kw, `"`, `""`)+`"`)
		}
	}
	if len(ftsTerms) > 0 {
		rows := []conversationHit{}
		ftsQuery := strings.Join(ftsTerms, " OR ")
		if err := db.SelectContext(ctx, &rows, query+` AND messages_fts MATCH ? ORDER BY m.created_at DESC LIMIT 40`, append(args, ftsQuery)...); err == nil && len(rows) > 0 {
			return formatConversationSection(rows, def, sources), nil
		}
	}
	var clauses []string
	likeArgs := append([]any{}, args...)
	for _, kw := range keywords {
		clauses = append(clauses, "messages_fts.content LIKE ?")
		likeArgs = append(likeArgs, "%"+kw+"%")
	}
	query += " AND (" + strings.Join(clauses, " OR ") + ") ORDER BY m.created_at DESC LIMIT 40"
	rows := []conversationHit{}
	if err := db.SelectContext(ctx, &rows, query, likeArgs...); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return formatConversationSection(rows, def, sources), nil
}

func formatConversationSection(rows []conversationHit, def struct {
	Include string
	Key     string
	Label   string
	Pri     int
}, sources *[]Source) *section {
	type conv struct {
		title string
		hits  []conversationHit
		seen  map[string]bool
	}
	order := []string{}
	byConv := map[string]*conv{}
	for _, h := range rows {
		c := byConv[h.ConversationID]
		if c == nil {
			c = &conv{title: h.Title, seen: map[string]bool{}}
			byConv[h.ConversationID] = c
			order = append(order, h.ConversationID)
		}
		if len(c.hits) >= 3 || c.seen[h.MessageID] {
			continue
		}
		c.seen[h.MessageID] = true
		c.hits = append(c.hits, h)
		if len(order) > 6 {
			break
		}
	}
	var b strings.Builder
	for i, cid := range order {
		if i >= 6 {
			break
		}
		c := byConv[cid]
		if len(c.hits) == 0 {
			continue
		}
		b.WriteString("### " + firstNonEmpty(c.title, cid) + "\n")
		b.WriteString("- conversation_id: `" + cid + "`\n")
		ids := []string{}
		for _, h := range c.hits {
			ids = append(ids, h.MessageID)
			text := strings.TrimSpace(h.Content)
			text = strings.Join(strings.Fields(text), " ")
			if utf8.RuneCountInString(text) > 320 {
				text = string([]rune(text)[:320]) + "…"
			}
			label := h.Role
			if h.Channel != "" && h.Channel != "final" {
				label += "/" + h.Channel
			}
			b.WriteString("- " + label + ": " + text + "\n")
		}
		b.WriteString("\n")
		*sources = append(*sources, Source{
			Type: "conversation", ID: cid, Title: c.title, ConversationID: cid, MessageIDs: ids,
		})
	}
	return &section{Key: def.Key, Label: def.Label, Priority: def.Pri, Content: strings.TrimSpace(b.String())}
}

func buildDocuments(ctx context.Context, db *sqlx.DB, project *app.Project, def struct {
	Include string
	Key     string
	Label   string
	Pri     int
}, sources *[]Source) (*section, error) {
	rows := []app.ProjectDocument{}
	if err := db.SelectContext(ctx, &rows, `SELECT * FROM project_documents WHERE project_id = ? AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 20`, project.ID); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for _, d := range rows {
		content := strings.TrimSpace(d.Content)
		if utf8.RuneCountInString(content) > 3000 {
			content = string([]rune(content)[:3000]) + "…"
		}
		b.WriteString("### " + d.Title + "\n")
		b.WriteString(content + "\n\n")
		*sources = append(*sources, Source{Type: "document", ID: d.ID, Title: d.Title})
	}
	return &section{Key: def.Key, Label: def.Label, Priority: def.Pri, Content: strings.TrimSpace(b.String())}, nil
}

func buildTasks(ctx context.Context, db *sqlx.DB, project *app.Project, def struct {
	Include string
	Key     string
	Label   string
	Pri     int
}, sources *[]Source) (*section, error) {
	rows := []app.ProjectTask{}
	if err := db.SelectContext(ctx, &rows, `SELECT * FROM project_tasks
		WHERE project_id = ? AND status <> 'cancelled' AND deleted_at IS NULL
		ORDER BY CASE status WHEN 'in_progress' THEN 0 WHEN 'blocked' THEN 1 WHEN 'todo' THEN 2 ELSE 3 END, updated_at DESC LIMIT 30`, project.ID); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for _, t := range rows {
		b.WriteString("- [" + strings.ToUpper(t.Status) + "] " + t.Title + "（优先级 " + t.Priority + "）\n")
		if strings.TrimSpace(t.Description) != "" {
			b.WriteString("  " + strings.TrimSpace(t.Description) + "\n")
		}
		*sources = append(*sources, Source{Type: "task", ID: t.ID, Title: t.Title, Status: t.Status})
	}
	return &section{Key: def.Key, Label: def.Label, Priority: def.Pri, Content: strings.TrimSpace(b.String())}, nil
}

func rawStringList(j app.RawJSON) []string {
	out := []string{}
	_ = app.RawJSONUnmarshal(j, &out)
	return out
}

// ExtractKeywords extracts task terms. It keeps Latin/alphanumeric words and
// adds CJK bigrams for unsegmented Chinese task descriptions so retrieval does
// not require a language-specific tokenizer.
func ExtractKeywords(task string) []string {
	const maxKeywords = 18
	var segments []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			segments = append(segments, string(cur))
			cur = nil
		}
	}
	for _, r := range task {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()
	stop := map[string]bool{
		"the": true, "and": true, "for": true, "with": true, "this": true, "that": true,
		"how": true, "what": true, "why": true, "from": true, "into": true, "about": true,
		"优化": true, "实现": true, "使用": true, "如何": true, "一个": true, "我们": true,
		"需要": true, "进行": true, "的": true,
	}
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] || len([]rune(s)) < 2 || stop[s] {
			return
		}
		if hasCJK(s) && len([]rune(s)) < 2 {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, seg := range segments {
		runes := []rune(seg)
		if hasCJK(seg) {
			if len(runes) <= 8 {
				add(seg)
			}
			for i := 0; i+1 < len(runes); i++ {
				if !unicode.IsLetter(runes[i]) && !unicode.IsDigit(runes[i]) {
					continue
				}
				pair := string(runes[i : i+2])
				add(pair)
				if len(out) >= maxKeywords {
					break
				}
			}
		} else {
			add(seg)
		}
		if len(out) >= maxKeywords {
			break
		}
	}
	if len(out) > maxKeywords {
		out = out[:maxKeywords]
	}
	return out
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
