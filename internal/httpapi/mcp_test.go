package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/coobox-89/itsm-open-project/internal/auth"
)

func TestMCPServer(t *testing.T) {
	h, tokens := rolesServer(t)
	agent := tokens[auth.RoleAgent]
	rpc := func(token, method string, params map[string]any) (int, map[string]any) {
		return do(t, h, token, http.MethodPost, "/api/v1/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	}
	meta := map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28"}

	if code, _ := rpc("", "server/discover", map[string]any{"_meta": meta}); code != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d", code)
	}
	if code, _ := rpc(tokens[auth.RoleRequester], "tools/list", nil); code != http.StatusForbidden {
		t.Fatalf("requester = %d", code)
	}
	code, out := rpc(agent, "server/discover", map[string]any{"_meta": meta})
	res, _ := out["result"].(map[string]any)
	if code != 200 || res["resultType"] != "complete" || res["supportedVersions"].([]any)[0] != "2026-07-28" {
		t.Fatalf("discover = %d %v", code, out)
	}
	code, out = rpc(agent, "tools/list", map[string]any{"_meta": map[string]any{"io.modelcontextprotocol/protocolVersion": "1900-01-01"}})
	if e, _ := out["error"].(map[string]any); code != 400 || e["code"] != float64(-32022) {
		t.Fatalf("old version = %d %v", code, out)
	}
	// Clients of the earlier revisions start with initialize.
	_, out = rpc(agent, "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if out["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatalf("initialize = %v", out)
	}
	_, out = rpc(agent, "tools/list", map[string]any{"_meta": meta})
	tools := out["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 7 || tools[0].(map[string]any)["name"] != "search_tickets" {
		t.Fatalf("tools = %v", tools)
	}

	_, out = rpc(agent, "tools/call", map[string]any{"_meta": meta, "name": "create_ticket", "arguments": map[string]any{"title": "Disco pieno su srv-01", "description": "Allarme del monitoraggio", "requester": "Anna Rossi"}})
	res = out["result"].(map[string]any)
	if res["isError"] != false {
		t.Fatalf("create = %v", out)
	}
	key := res["structuredContent"].(map[string]any)["key"].(string)
	_, out = rpc(agent, "tools/call", map[string]any{"_meta": meta, "name": "add_comment", "arguments": map[string]any{"key": key, "body": "Spazio liberato"}})
	if out["result"].(map[string]any)["isError"] != false {
		t.Fatalf("comment = %v", out)
	}
	_, out = rpc(agent, "tools/call", map[string]any{"_meta": meta, "name": "get_ticket", "arguments": map[string]any{"key": key}})
	text := out["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var got map[string]any
	_ = json.Unmarshal([]byte(text), &got)
	if !strings.Contains(got["transcript"].(string), "Spazio liberato") || !strings.Contains(got["transcript"].(string), "Nota interna di Luca Bassi") {
		t.Fatalf("ticket = %s", text)
	}
	_, out = rpc(agent, "tools/call", map[string]any{"_meta": meta, "name": "get_ticket", "arguments": map[string]any{"key": "INC-999999"}})
	if out["result"].(map[string]any)["isError"] != true {
		t.Fatalf("missing ticket = %v", out)
	}
	_, out = rpc(agent, "tools/call", map[string]any{"_meta": meta, "name": "rm_rf", "arguments": map[string]any{}})
	if e, _ := out["error"].(map[string]any); e["code"] != float64(-32602) {
		t.Fatalf("unknown tool = %v", out)
	}
	_, out = rpc(agent, "tools/call", map[string]any{"_meta": meta, "name": "search_tickets", "arguments": map[string]any{"query": "srv-01", "view": "all"}})
	if out["result"].(map[string]any)["structuredContent"].(map[string]any)["total"].(float64) < 1 {
		t.Fatalf("search = %v", out)
	}
	// Notifications get no answer.
	if code, _ := do(t, h, agent, http.MethodPost, "/api/v1/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); code != http.StatusAccepted {
		t.Fatalf("notification = %d", code)
	}
	if code, _ := do(t, h, agent, http.MethodGet, "/api/v1/mcp", nil); code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d", code)
	}
}
