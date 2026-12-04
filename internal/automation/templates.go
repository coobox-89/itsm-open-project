package automation

// Template is a ready workflow the console offers as a starting point.
type Template struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Graph       Graph  `json:"graph"`
}

// Templates returns the ready workflows. The approver is filled with the
// person given, to be replaced with the right manager in the editor.
func Templates(approverName, approverEmail, category string) []Template {
	return []Template{AssetRequest(approverName, approverEmail, category)}
}

// AssetRequest is the "richiesta asset aziendale" workflow: a service
// request for company equipment of one category waits for the manager's
// approval, then goes to triage and fulfilment or is rejected, and the
// requester is told by email. The service request process asks the same
// approval by catalog item; this rule does it by category.
func AssetRequest(approverName, approverEmail, category string) Template {
	n := func(id, typ string, x, y float64, data map[string]string) Node {
		return Node{ID: id, Type: typ, Position: Position{X: x, Y: y}, Data: data}
	}
	e := func(src, handle, dst string) Edge {
		id := "e-" + src + "-" + dst
		return Edge{ID: id, Source: src, Handle: handle, Target: dst}
	}
	return Template{
		Key:         "asset-request",
		Name:        "Richiesta asset aziendale",
		Description: "Il manager approva o respinge la richiesta di un PC, un telefono o un'altra dotazione; il richiedente riceve l'esito per email.",
		Graph: Graph{
			Nodes: []Node{
				n("start", Trigger, 0, 0, map[string]string{"label": "Nuova richiesta di asset", "event": "created", "ticketType": "request", "category": category}),
				n("to-approval", SetStage, 0, 150, map[string]string{"label": "In approvazione", "stage": "approval"}),
				n("manager", ApprovalNode, 0, 300, map[string]string{"label": "Autorizzazione del manager", "approverName": approverName, "approverEmail": approverEmail,
					"message": "{{ticket.requester}} chiede una dotazione aziendale. Approvi la spesa?"}),
				n("fulfil", SetStage, -220, 470, map[string]string{"label": "Avvia il triage", "stage": "triage"}),
				n("mail-ok", Email, -220, 620, map[string]string{"label": "Esito al richiedente", "to": "requester",
					"subject": "{{ticket.key}} approvata",
					"body":    "La tua richiesta \"{{ticket.title}}\" è stata approvata da {{approval.by}}. Il service desk la sta preparando.\n\n{{ticket.link}}"}),
				n("reject", SetStage, 220, 470, map[string]string{"label": "Respinta", "stage": "rejected"}),
				n("mail-ko", Email, 220, 620, map[string]string{"label": "Esito al richiedente", "to": "requester",
					"subject": "{{ticket.key}} non approvata",
					"body":    "La tua richiesta \"{{ticket.title}}\" non è stata approvata da {{approval.by}}.\nMotivo: {{approval.comment}}\n\n{{ticket.link}}"}),
			},
			Edges: []Edge{
				e("start", "", "to-approval"),
				e("to-approval", "", "manager"),
				e("manager", "approved", "fulfil"),
				e("fulfil", "", "mail-ok"),
				e("manager", "rejected", "reject"),
				e("reject", "", "mail-ko"),
			},
		},
	}
}
