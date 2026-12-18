package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"aimemory/internal/app"
)

// ExportConversation builds a portable JSON representation. Raw provider
// requests/responses and all canonical records are included. Reasoning data is
// omitted unless explicitly requested (the API requires reasoning:read for it).
func (s *Service) ExportConversation(ctx context.Context, id string, includeReasoning bool) (map[string]any, error) {
	conv, err := s.GetConversation(ctx, id)
	if err != nil {
		return nil, err
	}
	messages, err := s.ListMessages(ctx, id)
	if err != nil {
		return nil, err
	}
	runs, _, err := s.ListRuns(ctx, RunFilter{ConversationID: id, Limit: 200})
	if err != nil {
		return nil, err
	}
	runExports := make([]map[string]any, 0, len(runs))
	for _, run := range runs {
		item := map[string]any{"run": run}
		if events, err := s.RunEvents(ctx, run.ID); err == nil && len(events) > 0 {
			item["stream_events"] = events
		}
		if items, err := s.RunItems(ctx, run.ID); err == nil && len(items) > 0 {
			item["items"] = items
		}
		if req, err := s.RunRequest(ctx, run.ID); err == nil && req != nil {
			item["request_record"] = req
		}
		if resp, err := s.RunResponse(ctx, run.ID); err == nil && resp != nil {
			item["response_record"] = resp
		}
		if includeReasoning {
			if rr, err := s.RunReasoning(ctx, run.ID); err == nil {
				item["reasoning_records"] = rr
			}
		}
		runExports = append(runExports, item)
	}
	attachments := []app.Attachment{}
	_ = s.DB().SelectContext(ctx, &attachments, `SELECT * FROM attachments WHERE conversation_id = ? AND deleted_at IS NULL`, id)
	return map[string]any{
		"format":       "aimemory.conversation.v1",
		"exported_at":  app.Now(),
		"conversation": conv,
		"messages":     messages,
		"runs":         runExports,
		"attachments":  attachments,
	}, nil
}

// ExportProjectJSON bundles the project's knowledge, tasks, decisions,
// documents, context snapshots and full conversations into one JSON document.
func (s *Service) ExportProjectJSON(ctx context.Context, id string, includeReasoning bool) (map[string]any, error) {
	project, err := s.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	docs, _ := s.ListDocuments(ctx, id)
	decisions, _ := s.ListDecisions(ctx, id, "")
	tasks, _ := s.ListTasks(ctx, id, "")
	knowledge, _, _ := s.ListKnowledge(ctx, KnowledgeFilter{ProjectID: id, Limit: 200})
	snapshots, _ := s.ListSnapshots(ctx, id)
	convs, _, _ := s.ListConversations(ctx, ConversationFilter{ProjectID: id, Limit: 200})
	convExports := []map[string]any{}
	for _, c := range convs {
		ex, err := s.ExportConversation(ctx, c.ID, includeReasoning)
		if err != nil {
			return nil, err
		}
		convExports = append(convExports, ex)
	}
	return map[string]any{
		"format": "aimemory.project.v1", "exported_at": app.Now(), "project": project,
		"documents": docs, "decisions": decisions, "tasks": tasks, "knowledge": knowledge,
		"context_snapshots": snapshots, "conversations": convExports,
	}, nil
}

func ExportJSONBytes(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}

// ConversationMarkdown renders a readable transcript. Reasoning is only
// included when includeReasoning is true and is explicitly labelled as
// provider-returned data.
func (s *Service) ConversationMarkdown(ctx context.Context, id string, includeReasoning bool) (string, error) {
	conv, err := s.GetConversation(ctx, id)
	if err != nil {
		return "", err
	}
	messages, err := s.ListMessages(ctx, id)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# " + conv.Title + "\n\n")
	b.WriteString("- conversation_id: `" + conv.ID + "`\n")
	if conv.ProjectID != nil {
		b.WriteString("- project_id: `" + *conv.ProjectID + "`\n")
	}
	if conv.SourceModel != nil {
		b.WriteString("- model: `" + *conv.SourceModel + "`\n")
	}
	if conv.SourceProtocol != nil {
		b.WriteString("- protocol: `" + *conv.SourceProtocol + "`\n")
	}
	b.WriteString("\n")
	for _, m := range messages {
		b.WriteString(fmt.Sprintf("## %s / %s\n\n", m.Role, m.Channel))
		for _, p := range m.Content {
			switch p.Type {
			case "text", "refusal", "untrusted_text", "json":
				b.WriteString(p.Text + "\n\n")
			case "reasoning", "reasoning_summary":
				if !includeReasoning {
					b.WriteString("_（推理内容已省略，需要 reasoning:read 权限）_\n\n")
					continue
				}
				label := "Provider-returned reasoning"
				if p.Type == "reasoning_summary" {
					label = "Provider-returned reasoning summary"
				}
				b.WriteString("### " + label + "\n\n" + p.Text + "\n\n")
			case "tool_call":
				md := p.Metadata.JSON()
				name, _ := md["tool_name"].(string)
				callID, _ := md["call_id"].(string)
				b.WriteString("### Tool Call: " + name + "\n\n")
				b.WriteString("- call_id: `" + callID + "`\n\n```json\n" + p.Text + "\n```\n\n")
			case "tool_result":
				md := p.Metadata.JSON()
				callID, _ := md["call_id"].(string)
				b.WriteString("### Tool Result\n\n")
				b.WriteString("- call_id: `" + callID + "`\n\n```\n" + p.Text + "\n```\n\n")
			case "image", "audio", "video", "file":
				b.WriteString(fmt.Sprintf("_[%s content: mime=%s attachment=%s]_\n\n", p.Type, ptrValue(p.MimeType), ptrValue(p.AttachmentID)))
			case "citation":
				b.WriteString("> Citation: " + p.Text + "\n\n")
			default:
				b.WriteString("_[custom content: " + firstNonEmptyString(ptrValue(p.ProviderType), p.Type) + "]_\n\n")
			}
		}
	}
	return b.String(), nil
}

func ptrValue[T any](p *T) string {
	if p == nil {
		return ""
	}
	return fmt.Sprint(*p)
}

func (s *Service) ExportSnapshotMarkdown(ctx context.Context, id string) (string, error) {
	snap, err := s.GetSnapshot(ctx, id)
	if err != nil {
		return "", err
	}
	return snap.ContentMarkdown, nil
}
