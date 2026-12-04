package ticket

// The processes every tenant starts from, one per ticket type and model.
// The incident process follows the classic ITIL incident management flow:
// logging, triage, "is it a service request?", "is it a major incident?",
// diagnosis, functional escalation to second or third level, "do we need
// more information?", investigation, resolution and closure three days
// after the resolution.

type pb struct {
	g ProcessGraph
}

func (b *pb) node(id, typ string, x, y float64, data map[string]string) *pb {
	b.g.Nodes = append(b.g.Nodes, PNode{ID: id, Type: typ, Position: PPosition{X: x, Y: y}, Data: data})
	return b
}

func (b *pb) edge(src, handle, dst string) *pb {
	id := "e_" + src + "_" + dst
	if handle != "" {
		id += "_" + handle
	}
	b.g.Edges = append(b.g.Edges, PEdge{ID: id, Source: src, Handle: handle, Target: dst})
	return b
}

func m(kv ...string) map[string]string {
	out := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

const (
	row = 150.0
	col = 340.0
)

func incidentProcess(mode string) ProcessGraph {
	b := &pb{}
	b.node("start", PStart, 0, 0, m("label", "Ingresso", "channels", "event,portal,phone,email"))
	b.node("new", PStage, 0, row, m("label", "Registrazione", "status", "new", "hint", "Incident registrato con i dati del richiedente e del servizio",
		"show", "channel,contact,service,ci,impact,urgency"))
	triage := m("label", "Triage", "status", "in_progress", "hint", "Presa in carico, categorizzazione, prioritizzazione e assegnazione",
		"checklist", "ack,category,priority,assignee", "show", "impact,urgency,major,affectedUsers")
	if mode == ModeITIL {
		triage["show"] += ",group,level"
		triage["require"] = "group"
	} else {
		triage["show"] += ",swarmType,skills"
		triage["require"] = "swarmType"
	}
	b.node("triage", PStage, 0, 2*row, triage)
	b.node("d_sr", PDecision, 0, 3*row, m("label", "È una service request?", "mode", "manual"))
	b.node("to_request", PConvert, col, 3*row, m("label", "Evasione della service request", "to", TypeRequest))
	b.node("d_major", PDecision, 0, 4*row, m("label", "È un major incident?", "mode", "auto", "field", "major", "op", "eq", "value", "yes"))
	b.node("n_major", PNotify, -col, 4*row, m("label", "Avvisa il responsabile", "to", "admin",
		"message", "Major incident {{ticket.key}}: {{ticket.title}}. Avviata la procedura di major incident."))
	b.edge("start", "", "new").edge("new", "", "triage").edge("triage", "", "d_sr")
	b.edge("d_sr", "yes", "to_request").edge("d_sr", "no", "d_major").edge("d_major", "yes", "n_major")

	if mode == ModeSwarming {
		b.node("major", PStage, -col, 5*row, m("label", "Procedura major incident", "status", "in_progress", "kind", "swarm",
			"hint", "Severity swarm: tutti gli esperti subito, un owner coordina e comunica", "show", "affectedUsers,symptoms,workaround"))
		b.node("swarm", PStage, 0, 5*row, m("label", "Nello sciame", "status", "in_progress", "kind", "swarm",
			"hint", "Lo sciame diagnostica e risolve insieme, guidato da un owner, senza livelli", "show", "symptoms,skills,workaround,problem", "require", "symptoms"))
		b.node("waiting", PStage, col, 6*row, m("label", "In attesa di informazioni", "status", "pending", "hint", "In attesa del richiedente o di terzi: SLA in pausa",
			"entry", "infoRequested"))
		b.node("resolved", PStage, 0, 7*row, m("label", "Risoluzione", "status", "resolved", "hint", "Soluzione applicata, in attesa di conferma: si chiude da solo dopo 3 giorni",
			"entry", "resolutionCode,resolution", "autoCloseDays", "3"))
		b.node("closed", PStage, 0, 8*row, m("label", "Chiusura", "status", "closed", "hint", "Chiuso dopo la conferma o dopo 3 giorni dalla risoluzione"))
		b.edge("n_major", "", "major").edge("d_major", "no", "swarm").edge("major", "", "resolved")
		b.edge("swarm", "", "waiting").edge("swarm", "", "resolved").edge("waiting", "", "swarm")
		b.edge("resolved", "", "closed").edge("resolved", "", "swarm")
		return b.g
	}
	b.node("major", PStage, -col, 5*row, m("label", "Procedura major incident", "status", "in_progress",
		"hint", "Gestione dedicata: team di crisi, comunicazioni frequenti, review a fine incidente", "show", "affectedUsers,symptoms,workaround"))
	b.node("diagnosis", PStage, 0, 5*row, m("label", "Diagnosi", "status", "in_progress", "hint", "Diagnosi iniziale del service desk",
		"show", "symptoms,workaround,problem", "require", "symptoms"))
	b.node("d_func", PDecision, 0, 6*row, m("label", "Serve un'escalation funzionale?", "mode", "manual"))
	b.node("l2", PStage, col, 7*row, m("label", "Escalation 2° / 3° livello", "status", "in_progress", "hint", "Escalation funzionale agli specialisti o ai fornitori",
		"show", "level,group", "entry", "escalationReason"))
	b.node("d_info", PDecision, -col, 6*row, m("label", "Servono più informazioni?", "mode", "manual"))
	b.node("n_escal", PNotify, -col, 7*row, m("label", "Gestione escalation", "to", "assignee",
		"message", "{{ticket.key}} è in attesa di informazioni: sollecita il richiedente se non risponde."))
	b.node("waiting", PStage, -col, 8*row, m("label", "In attesa di informazioni", "status", "pending", "hint", "In attesa del richiedente o di terzi: SLA in pausa",
		"entry", "infoRequested"))
	b.node("investigation", PStage, 0, 8*row, m("label", "Investigazione e diagnosi", "status", "in_progress", "hint", "Analisi approfondita fino alla soluzione",
		"show", "symptoms,workaround,problem"))
	b.node("resolved", PStage, 0, 9*row, m("label", "Risoluzione", "status", "resolved", "hint", "Soluzione applicata, in attesa di conferma: si chiude da solo dopo 3 giorni",
		"entry", "resolutionCode,resolution", "autoCloseDays", "3"))
	b.node("closed", PStage, 0, 10*row, m("label", "Chiusura", "status", "closed", "hint", "Chiuso dopo la conferma o dopo 3 giorni dalla risoluzione"))
	b.edge("n_major", "", "major").edge("d_major", "no", "diagnosis").edge("major", "", "resolved")
	b.edge("diagnosis", "", "d_func").edge("d_func", "yes", "l2").edge("d_func", "no", "d_info")
	b.edge("d_info", "yes", "n_escal").edge("n_escal", "", "waiting").edge("d_info", "no", "investigation")
	b.edge("waiting", "", "diagnosis").edge("l2", "", "investigation")
	b.edge("investigation", "", "resolved").edge("investigation", "", "waiting")
	b.edge("resolved", "", "closed").edge("resolved", "", "investigation")
	return b.g
}

func requestProcess(mode string) ProcessGraph {
	b := &pb{}
	b.node("start", PStart, 0, 0, m("label", "Ingresso", "channels", "portal,email,phone"))
	b.node("new", PStage, 0, row, m("label", "Registrazione", "status", "new", "auto", "yes",
		"hint", "Richiesta dal catalogo: prosegue da sola appena è scelto l'elemento del catalogo",
		"show", "channel,catalogItem,beneficiary,neededBy,quantity,justification,costCenter,location", "require", "catalogItem"))
	b.node("d_appr", PDecision, 0, 2*row, m("label", "Richiede approvazione?", "mode", "auto", "field", "approvalRequired", "op", "eq", "value", "yes"))
	b.node("approval", PApproval, col, 3*row, m("label", "Approvazione del responsabile", "approver", "manager",
		"message", "{{ticket.requester}} chiede: {{ticket.title}}. Approvi la richiesta?"))
	b.node("mail_ok", PEmail, col, 4*row, m("label", "Conferma al richiedente", "to", "requester", "subject", "{{ticket.key}} approvata",
		"body", "La tua richiesta \"{{ticket.title}}\" è stata approvata da {{approval.by}}. Il service desk la sta preparando.\n\n{{ticket.link}}"))
	b.node("mail_ko", PEmail, 2*col, 4*row, m("label", "Esito al richiedente", "to", "requester", "subject", "{{ticket.key}} non approvata",
		"body", "La tua richiesta \"{{ticket.title}}\" non è stata approvata da {{approval.by}}.\nMotivo: {{approval.comment}}\n\n{{ticket.link}}"))
	b.node("rejected", PStage, 2*col, 5*row, m("label", "Respinta", "status", "closed", "hint", "Non approvata"))
	triage := m("label", "Triage", "status", "in_progress", "hint", "Presa in carico, categorizzazione e assegnazione al gruppo di evasione",
		"checklist", "ack,category,assignee")
	if mode == ModeITIL {
		triage["show"], triage["require"] = "group", "group"
	} else {
		triage["show"] = "skills"
	}
	b.node("triage", PStage, 0, 4*row, triage)
	work := m("label", "Evasione", "status", "in_progress", "hint", "Il gruppo di supporto evade la richiesta", "show", "fulfillmentNotes,neededBy")
	workID := "fulfillment"
	if mode == ModeSwarming {
		work = m("label", "Nello sciame", "status", "in_progress", "kind", "swarm", "hint", "Lo sciame evade la richiesta insieme, guidato da un owner",
			"show", "fulfillmentNotes,neededBy,skills")
		workID = "swarm"
	}
	b.node(workID, PStage, 0, 5*row, work)
	b.node("waiting", PStage, -col, 6*row, m("label", "In attesa", "status", "pending", "hint", "In attesa del richiedente: SLA in pausa"))
	b.node("fulfilled", PStage, 0, 7*row, m("label", "Evasa", "status", "resolved", "hint", "Richiesta evasa: si chiude da sola dopo 3 giorni",
		"entry", "resolutionCode,fulfillmentNotes", "autoCloseDays", "3"))
	b.node("closed", PStage, 0, 8*row, m("label", "Chiusa", "status", "closed", "hint", "Chiusa dopo la conferma"))
	b.edge("start", "", "new").edge("new", "", "d_appr")
	b.edge("d_appr", "yes", "approval").edge("d_appr", "no", "triage")
	b.edge("approval", "approved", "mail_ok").edge("mail_ok", "", "triage").edge("approval", "rejected", "mail_ko").edge("mail_ko", "", "rejected")
	b.edge("triage", "", workID).edge(workID, "", "waiting").edge(workID, "", "fulfilled").edge("waiting", "", workID)
	b.edge("fulfilled", "", "closed").edge("fulfilled", "", workID)
	return b.g
}

func problemProcess(mode string) ProcessGraph {
	b := &pb{}
	b.node("start", PStart, 0, 0, m("label", "Ingresso", "channels", "incident,trend,event"))
	b.node("new", PStage, 0, row, m("label", "Registrazione", "status", "new", "hint", "Problema registrato a partire da incident ricorrenti o dall'analisi dei trend",
		"show", "source,incidents,service,ci,impact,urgency", "require", "source"))
	triage := m("label", "Triage", "status", "in_progress", "hint", "Presa in carico, categorizzazione, prioritizzazione e assegnazione",
		"checklist", "ack,category,priority,assignee", "show", "impact,urgency")
	analysis := m("label", "Analisi delle cause", "status", "in_progress", "hint", "Ricerca della causa radice",
		"show", "rcaMethod,rootCause,workaround", "require", "rcaMethod,rootCause")
	if mode == ModeITIL {
		triage["show"] += ",group"
	} else {
		triage["show"] += ",swarmType,skills"
		analysis["label"], analysis["kind"] = "Sciame di analisi", "swarm"
		analysis["hint"] = "Backlog swarm: gli esperti cercano insieme la causa radice"
	}
	b.node("triage", PStage, 0, 2*row, triage)
	b.node("analysis", PStage, 0, 3*row, analysis)
	b.node("d_wa", PDecision, 0, 4*row, m("label", "C'è un workaround?", "mode", "manual"))
	b.node("set_ke", PSetField, col, 4*row, m("label", "Registra l'errore noto", "field", "knownError", "value", "yes"))
	b.node("known_error", PStage, col, 5*row, m("label", "Errore noto", "status", "in_progress", "hint", "Causa nota e workaround documentato nel KEDB",
		"show", "workaround,knownError", "entry", "workaround"))
	b.node("d_chg", PDecision, 0, 6*row, m("label", "Serve un change per la soluzione?", "mode", "manual"))
	b.node("open_chg", PCreate, -col, 6*row, m("label", "Apri il change", "ticketType", TypeChange,
		"title", "Soluzione definitiva per {{ticket.key}}: {{ticket.title}}", "linkField", "change", "backField", "problem"))
	b.node("awaiting_change", PStage, -col, 7*row, m("label", "In attesa del change", "status", "pending", "hint", "La soluzione definitiva passa dal change collegato",
		"show", "change"))
	b.node("resolved", PStage, 0, 8*row, m("label", "Risolto", "status", "resolved", "hint", "Causa rimossa", "show", "resolution,lessons", "entry", "resolution"))
	b.node("closed", PStage, 0, 9*row, m("label", "Chiuso", "status", "closed", "hint", "Chiuso con le lezioni apprese", "show", "lessons"))
	b.edge("start", "", "new").edge("new", "", "triage").edge("triage", "", "analysis").edge("analysis", "", "d_wa")
	b.edge("d_wa", "yes", "set_ke").edge("set_ke", "", "known_error").edge("d_wa", "no", "d_chg").edge("known_error", "", "d_chg")
	b.edge("d_chg", "yes", "open_chg").edge("open_chg", "", "awaiting_change").edge("d_chg", "no", "resolved")
	b.edge("awaiting_change", "", "resolved").edge("resolved", "", "closed").edge("resolved", "", "analysis")
	return b.g
}

func changeProcess(mode string) ProcessGraph {
	b := &pb{}
	b.node("start", PStart, 0, 0, m("label", "Ingresso", "channels", "rfc,problem"))
	b.node("new", PStage, 0, row, m("label", "Richiesta di change (RFC)", "status", "new", "hint", "Il richiedente descrive il change e il suo tipo",
		"show", "changeType,reason,service,ci,problem", "require", "changeType,reason"))
	b.node("d_std", PDecision, 0, 2*row, m("label", "È un change standard?", "mode", "auto", "field", "changeType", "op", "eq", "value", "standard"))
	assess := m("label", "Valutazione", "status", "in_progress", "hint", "Analisi di impatto e rischio, piani di implementazione, rollback e test",
		"show", "impact,risk,implementationPlan,rollbackPlan,testPlan,downtime", "require", "risk,implementationPlan,rollbackPlan")
	if mode == ModeITIL {
		assess["show"] += ",changeAuthority"
	} else {
		assess["show"] += ",peerReviewer"
		assess["require"] += ",peerReviewer"
	}
	b.node("assessment", PStage, 0, 3*row, assess)
	b.node("d_emerg", PDecision, 0, 4*row, m("label", "È un change di emergenza?", "mode", "auto", "field", "changeType", "op", "eq", "value", "emergency"))
	if mode == ModeITIL {
		b.node("approval", PApproval, col, 5*row, m("label", "Approvazione del CAB", "approver", "admin",
			"message", "Il change {{ticket.key}} \"{{ticket.title}}\" è pronto per il CAB. Approvi?"))
		b.node("ecab", PApproval, -col, 5*row, m("label", "Approvazione ECAB", "approver", "admin",
			"message", "Change di emergenza {{ticket.key}} \"{{ticket.title}}\": serve l'approvazione dell'ECAB."))
	} else {
		b.node("approval", PApproval, col, 5*row, m("label", "Revisione tra pari", "approver", "field:peerReviewer",
			"message", "Ti chiediamo di rivedere il change {{ticket.key}} \"{{ticket.title}}\" al posto del CAB."))
		b.node("ecab", PApproval, -col, 5*row, m("label", "Approvazione di emergenza", "approver", "admin",
			"message", "Change di emergenza {{ticket.key}} \"{{ticket.title}}\": serve un'approvazione rapida."))
	}
	sched := m("label", "Pianificato", "status", "in_progress", "hint", "Approvato e pianificato nella finestra di rilascio",
		"show", "plannedStart,plannedEnd,implementer", "entry", "plannedStart,plannedEnd")
	if mode == ModeITIL {
		sched["show"] += ",cabDate"
	}
	b.node("scheduled", PStage, 0, 6*row, sched)
	b.node("implementation", PStage, 0, 7*row, m("label", "In implementazione", "status", "in_progress", "hint", "Change in corso secondo il piano",
		"show", "implementer,implementationPlan,rollbackPlan"))
	b.node("review", PStage, 0, 8*row, m("label", "Revisione", "status", "in_progress", "hint", "Revisione post implementazione: esito e lezioni apprese",
		"show", "outcome,pir", "require", "outcome,pir"))
	b.node("closed", PStage, 0, 9*row, m("label", "Chiuso", "status", "closed", "hint", "Change completato e revisionato"))
	b.node("mail_ko", PEmail, 2*col, 6*row, m("label", "Esito al richiedente", "to", "requester", "subject", "{{ticket.key}} non approvato",
		"body", "Il change \"{{ticket.title}}\" non è stato approvato da {{approval.by}}.\nMotivo: {{approval.comment}}\n\n{{ticket.link}}"))
	b.node("rejected", PStage, 2*col, 7*row, m("label", "Respinto", "status", "closed", "hint", "Non approvato"))
	b.edge("start", "", "new").edge("new", "", "d_std").edge("d_std", "yes", "scheduled").edge("d_std", "no", "assessment")
	b.edge("assessment", "", "d_emerg").edge("d_emerg", "yes", "ecab").edge("d_emerg", "no", "approval")
	b.edge("approval", "approved", "scheduled").edge("approval", "rejected", "mail_ko")
	b.edge("ecab", "approved", "scheduled").edge("ecab", "rejected", "mail_ko").edge("mail_ko", "", "rejected")
	b.edge("scheduled", "", "implementation").edge("implementation", "", "review").edge("review", "", "closed")
	return b.g
}

// DefaultProcess returns the ready process of a ticket type in a model.
func DefaultProcess(typ, mode string) ProcessGraph {
	switch typ {
	case TypeRequest:
		return requestProcess(mode)
	case TypeProblem:
		return problemProcess(mode)
	case TypeChange:
		return changeProcess(mode)
	default:
		return incidentProcess(mode)
	}
}
