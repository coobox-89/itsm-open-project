package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/kb"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// A Model Context Protocol server: AI assistants and agents (in an IDE, a
// chat client, an automation) work the service desk through tools, signed
// in with an API token of the workspace. It speaks the stateless revision
// 2026-07-28 (server/discover, no sessions) and the earlier revisions with
// the initialize handshake, over Streamable HTTP with JSON answers.

const mcpLatest = "2026-07-28"

var mcpVersions = []string{mcpLatest, "2025-11-25", "2025-06-18", "2025-03-26"}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
	write       bool
	run         func(ctx context.Context, h *handlers, p auth.Principal, args map[string]any) (any, error)
}

func obj(required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func argStr(a map[string]any, k string) string {
	v, _ := a[k].(string)
	return strings.TrimSpace(v)
}

func argInt(a map[string]any, k string) int {
	if v, ok := a[k].(float64); ok {
		return int(v)
	}
	return 0
}

var readOnly = map[string]any{"readOnlyHint": true}

// mcpTools are the tools offered, in a fixed order.
var mcpTools = []mcpTool{
	{Name: "search_tickets", Title: "Cerca ticket", Annotations: readOnly,
		Description: "Cerca i ticket del service desk per testo, vista (open, mine, unassigned, breached, all) e tipo (incident, request, problem, change).",
		InputSchema: obj(nil, map[string]any{"query": str("Testo da cercare"), "view": str("open, mine, unassigned, breached, resolved o all (default open)"),
			"type": str("incident, request, problem o change"), "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 50}}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			view := argStr(a, "view")
			if view == "" {
				view = "open"
			}
			limit := argInt(a, "limit")
			if limit < 1 || limit > 50 {
				limit = 20
			}
			page, err := h.o.Tickets.Search(ctx, p.TenantID, ticket.Query{Q: argStr(a, "query"), View: view, Type: argStr(a, "type"), Limit: limit})
			if err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for _, t := range page.Items {
				out = append(out, map[string]any{"key": t.Key, "title": t.Title, "type": t.Type, "priority": t.Priority, "status": t.Status, "stage": t.Stage,
					"requester": t.Requester, "assignee": t.Assignee, "organization": t.Organization, "sla": t.SLA.State, "updatedAt": t.UpdatedAt})
			}
			return map[string]any{"total": page.Total, "tickets": out}, nil
		}},
	{Name: "get_ticket", Title: "Leggi un ticket", Annotations: readOnly,
		Description: "Legge un ticket con descrizione, campi ITIL, messaggi e note interne, dato il codice (es. INC-12).",
		InputSchema: obj([]string{"key"}, map[string]any{"key": str("Codice del ticket, es. INC-12")}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			t, err := h.o.Tickets.Get(ctx, p.TenantID, argStr(a, "key"))
			if err != nil {
				return nil, err
			}
			return map[string]any{"key": t.Key, "id": t.ID, "fields": t.Fields, "sla": t.SLA, "tags": t.Tags, "transcript": ticket.Transcript(t, 30000)}, nil
		}},
	{Name: "similar_tickets", Title: "Ticket simili", Annotations: readOnly,
		Description: "Trova i ticket più simili a uno dato, con la soluzione applicata quando c'è.",
		InputSchema: obj([]string{"key"}, map[string]any{"key": str("Codice del ticket, es. INC-12")}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			return h.o.Tickets.SimilarTickets(ctx, p.TenantID, argStr(a, "key"), 8)
		}},
	{Name: "search_knowledge", Title: "Cerca nella knowledge base", Annotations: readOnly,
		Description: "Cerca negli articoli pubblicati della knowledge base.",
		InputSchema: obj([]string{"query"}, map[string]any{"query": str("Testo da cercare")}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			if h.o.KB == nil {
				return nil, errors.New("la knowledge base non è attiva")
			}
			page, err := h.o.KB.List(ctx, p.TenantID, kb.Query{Q: argStr(a, "query"), Status: "published", Limit: 10})
			if err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for _, x := range page.Items {
				body := x.Body
				if len(body) > 4000 {
					body = body[:4000] + "…"
				}
				out = append(out, map[string]any{"key": x.Key, "title": x.Title, "summary": x.Summary, "body": body})
			}
			return out, nil
		}},
	{Name: "create_ticket", Title: "Apri un ticket", write: true,
		Description: "Apre un ticket. Il richiedente è un nome della rubrica o un indirizzo email.",
		InputSchema: obj([]string{"title", "description"}, map[string]any{"type": str("incident (default), request, problem o change"), "title": str("Oggetto"),
			"description": str("Descrizione"), "requester": str("Nome o email del richiedente"), "priority": map[string]any{"type": "integer", "minimum": 1, "maximum": 4}}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			t, err := h.o.Tickets.Create(ctx, p.TenantID, p.Name, ticket.CreateInput{Type: argStr(a, "type"), Title: argStr(a, "title"),
				Description: argStr(a, "description"), Requester: argStr(a, "requester"), Priority: argInt(a, "priority")})
			if err != nil {
				return nil, err
			}
			return map[string]any{"key": t.Key, "id": t.ID, "priority": t.Priority, "stage": t.Stage}, nil
		}},
	{Name: "add_comment", Title: "Scrivi sul ticket", write: true,
		Description: "Aggiunge una nota interna (default) o una risposta al richiedente, che la riceve per email.",
		InputSchema: obj([]string{"key", "body"}, map[string]any{"key": str("Codice del ticket"), "body": str("Testo"), "kind": str("note (default) o reply")}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			t, err := h.o.Tickets.Get(ctx, p.TenantID, argStr(a, "key"))
			if err != nil {
				return nil, err
			}
			kind := argStr(a, "kind")
			if kind == "" {
				kind = "note"
			}
			t, err = h.o.Tickets.AddComment(ctx, p.TenantID, p.Name, t.ID, ticket.CommentInput{Kind: kind, Body: argStr(a, "body")})
			if err != nil {
				return nil, err
			}
			return map[string]any{"key": t.Key, "messages": len(t.Comments)}, nil
		}},
	{Name: "update_ticket", Title: "Aggiorna il ticket", write: true,
		Description: "Cambia fase, priorità o assegnatario di un ticket. Il cambio di fase segue il processo del tipo di ticket.",
		InputSchema: obj([]string{"key"}, map[string]any{"key": str("Codice del ticket"), "stage": str("Chiave della fase di arrivo"),
			"priority": map[string]any{"type": "integer", "minimum": 1, "maximum": 4}, "assignee": str("Nome dell'agente; vuoto per togliere l'assegnazione")}),
		run: func(ctx context.Context, h *handlers, p auth.Principal, a map[string]any) (any, error) {
			t, err := h.o.Tickets.Get(ctx, p.TenantID, argStr(a, "key"))
			if err != nil {
				return nil, err
			}
			var in ticket.UpdateInput
			if v := argStr(a, "stage"); v != "" {
				in.Stage = &v
			}
			if v := argInt(a, "priority"); v != 0 {
				in.Priority = &v
			}
			if v, ok := a["assignee"].(string); ok {
				v = strings.TrimSpace(v)
				in.Assignee = &v
			}
			if h.o.Automations != nil {
				t, err = h.o.Automations.Move(ctx, p.TenantID, p.Name, t.ID, in)
			} else {
				t, err = h.o.Tickets.Update(ctx, p.TenantID, p.Name, t.ID, in)
			}
			if err != nil {
				return nil, err
			}
			return map[string]any{"key": t.Key, "stage": t.Stage, "status": t.Status, "priority": t.Priority, "assignee": t.Assignee}, nil
		}},
}

func (h *handlers) mcp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "usa POST")
		return
	}
	// Browsers may not call the server from other sites.
	if o := r.Header.Get("Origin"); o != "" && h.o.Auth != nil && h.o.Auth.PublicURL != "" && !strings.HasPrefix(o, strings.TrimRight(h.o.Auth.PublicURL, "/")) {
		writeError(w, http.StatusForbidden, "origine non ammessa")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "richiesta illeggibile")
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"jsonrpc": "2.0", "id": nil, "error": rpcError{Code: -32700, Message: "JSON-RPC non valido"}})
		return
	}
	// Notifications (no id) are acknowledged and need no answer.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var params struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Name            string         `json:"name"`
		Arguments       map[string]any `json:"arguments"`
		Meta            map[string]any `json:"_meta"`
	}
	_ = json.Unmarshal(req.Params, &params)
	version, _ := params.Meta["io.modelcontextprotocol/protocolVersion"].(string)
	if version == "" {
		version = r.Header.Get("MCP-Protocol-Version")
	}
	reply := func(status int, result any, rerr *rpcError) {
		body := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if rerr != nil {
			body["error"] = rerr
		} else {
			body["result"] = result
		}
		writeJSON(w, status, body)
	}
	if version != "" && req.Method != "initialize" && !supported(version) {
		reply(http.StatusBadRequest, nil, &rpcError{Code: -32022, Message: "Unsupported protocol version", Data: map[string]any{"supported": mcpVersions, "requested": version}})
		return
	}
	serverInfo := map[string]any{"name": "alveo", "title": "Alveo service desk", "version": "1"}
	instructions := "Strumenti del service desk Alveo: cerca e leggi i ticket, trova ticket simili e articoli della knowledge base, apri ticket, scrivi note o risposte e cambia fase, priorità o assegnatario. I codici dei ticket sono come INC-12, REQ-3, PRB-1, CHG-4."
	p := principal(r)
	switch req.Method {
	case "server/discover":
		reply(http.StatusOK, map[string]any{"resultType": "complete", "supportedVersions": mcpVersions, "capabilities": map[string]any{"tools": map[string]any{}},
			"instructions": instructions, "_meta": map[string]any{"io.modelcontextprotocol/serverInfo": serverInfo}}, nil)
	case "initialize":
		v := params.ProtocolVersion
		if !supported(v) || v == mcpLatest {
			v = mcpVersions[1]
		}
		reply(http.StatusOK, map[string]any{"protocolVersion": v, "capabilities": map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo": serverInfo, "instructions": instructions}, nil)
	case "ping":
		reply(http.StatusOK, map[string]any{}, nil)
	case "tools/list":
		list := []mcpTool{}
		for _, t := range mcpTools {
			if !t.write || p.Can(auth.RoleAgent) {
				list = append(list, t)
			}
		}
		reply(http.StatusOK, map[string]any{"resultType": "complete", "tools": list, "ttlMs": 300000, "cacheScope": "private"}, nil)
	case "tools/call":
		var tool *mcpTool
		for i := range mcpTools {
			if mcpTools[i].Name == params.Name {
				tool = &mcpTools[i]
			}
		}
		if tool == nil {
			reply(http.StatusOK, nil, &rpcError{Code: -32602, Message: "strumento sconosciuto: " + params.Name})
			return
		}
		if n := r.Header.Get("Mcp-Name"); n != "" && n != params.Name {
			reply(http.StatusBadRequest, nil, &rpcError{Code: -32020, Message: fmt.Sprintf("Header mismatch: Mcp-Name %q does not match %q", n, params.Name)})
			return
		}
		if params.Arguments == nil {
			params.Arguments = map[string]any{}
		}
		out, err := tool.run(r.Context(), h, p, params.Arguments)
		if err != nil {
			msg := "errore interno"
			var ve ticket.ValidationError
			switch {
			case errors.As(err, &ve):
				msg = ve.Msg
			case errors.Is(err, ticket.ErrNotFound):
				msg = "ticket non trovato"
			default:
				msg = err.Error()
			}
			reply(http.StatusOK, map[string]any{"resultType": "complete", "isError": true, "content": []map[string]any{{"type": "text", "text": msg}}}, nil)
			return
		}
		text, _ := json.MarshalIndent(out, "", "  ")
		reply(http.StatusOK, map[string]any{"resultType": "complete", "isError": false, "content": []map[string]any{{"type": "text", "text": string(text)}},
			"structuredContent": out}, nil)
	default:
		reply(http.StatusOK, nil, &rpcError{Code: -32601, Message: "metodo non supportato: " + req.Method})
	}
}

func supported(v string) bool {
	for _, x := range mcpVersions {
		if x == v {
			return true
		}
	}
	return false
}
