package api_test

import (
	"net/http"
	"testing"
)

type messagePageResponse struct {
	Items []struct {
		ID       string `json:"id"`
		Sequence int    `json:"sequence"`
	} `json:"items"`
	Total int `json:"total"`
}

func TestConversationMessagesPage(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "消息分页测试")
	conversationID, _ := importConversation(t, e, projectID, "消息分页")

	status, body := e.call(http.MethodGet, "/api/v1/conversations/"+conversationID+"/messages?limit=1&order=asc", "service", nil)
	requireStatus(t, "messages asc page", status, http.StatusOK, body)
	asc := decode[messagePageResponse](t, body, "messages asc page")
	if asc.Total == 0 || len(asc.Items) != 1 {
		t.Fatalf("messages asc page = %+v", asc)
	}

	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+conversationID+"/messages?limit=1&order=desc", "service", nil)
	requireStatus(t, "messages desc page", status, http.StatusOK, body)
	desc := decode[messagePageResponse](t, body, "messages desc page")
	if desc.Total != asc.Total || len(desc.Items) != 1 {
		t.Fatalf("messages desc page = %+v", desc)
	}
	if asc.Total > 1 && asc.Items[0].ID == desc.Items[0].ID {
		t.Fatalf("ascending and descending pages returned the same edge message: %+v %+v", asc, desc)
	}
}
