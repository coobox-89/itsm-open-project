package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// seed creates the demo tenant with realistic, entirely fictional data:
// settings, categories, people and tickets at different points of their life.
func seed(ctx context.Context, pool *pgxpool.Pool, svc *ticket.Service, adm *admin.Service, auto *automation.Service) error {
	if err := db.CreateTenant(ctx, pool, DemoTenantID, "Demo MSP"); err != nil {
		return err
	}
	existing, err := svc.List(ctx, DemoTenantID, 1)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		slog.Info("demo tenant already seeded")
		return nil
	}
	const actor = "seed"

	st := admin.Defaults()
	st.Organization = "Nordest Servizi IT"
	if _, err := adm.SaveSettings(ctx, DemoTenantID, actor, st); err != nil {
		return err
	}
	cats := []admin.Category{
		{Name: "Rete e VPN", Color: "#3d5afe", Description: "Connettività, VPN, Wi-Fi e firewall"},
		{Name: "Email e collaborazione", Color: "#7a5af8", Description: "Posta, Teams, calendari"},
		{Name: "Accessi e account", Color: "#ff2e7e", Description: "Password, MFA, permessi"},
		{Name: "Postazioni di lavoro", Color: "#06aed4", Description: "PC, portatili, monitor e periferiche"},
		{Name: "Stampanti", Color: "#f79009", Description: "Stampanti e scanner"},
		{Name: "Applicazioni", Color: "#12b76a", Description: "Gestionale, CRM e software di reparto"},
		{Name: "Sicurezza", Color: "#f04438", Description: "Phishing, malware, incidenti di sicurezza"},
		{Name: "Altro", Color: "#8a92b2", Description: "Tutto ciò che non rientra nelle altre categorie"},
	}
	for _, c := range cats {
		c.Active = true
		if _, err := adm.SaveCategory(ctx, DemoTenantID, actor, c); err != nil {
			return err
		}
	}
	people := []admin.Person{
		{Name: "Giulia Ferri", Email: "giulia.ferri@example.com", Role: "admin", Team: "Service Desk", Skills: []string{"ITIL", "Processi"}},
		{Name: "Luca Bassi", Email: "luca.bassi@example.com", Role: "agent", Team: "Service Desk", Skills: []string{"Postazioni", "Stampanti"}},
		{Name: "Marta Colombo", Email: "marta.colombo@example.com", Role: "agent", Team: "Reti", Skills: []string{"VPN", "Firewall", "Wi-Fi"}},
		{Name: "Omar Haddad", Email: "omar.haddad@example.com", Role: "agent", Team: "Applicazioni", Skills: []string{"Gestionale", "SQL"}},
		{Name: "Irene Vitale", Email: "irene.vitale@example.com", Role: "agent", Team: "Sicurezza", Skills: []string{"Phishing", "M365", "MFA"}},
		{Name: "Anna Rossi", Email: "anna.rossi@example.com", Role: "requester", Team: "Amministrazione"},
		{Name: "Federica Conti", Email: "federica.conti@example.com", Role: "requester", Team: "Sede di Bologna"},
	}
	for _, p := range people {
		p.Active = true
		if _, err := adm.SavePerson(ctx, DemoTenantID, actor, p); err != nil {
			return err
		}
	}

	cal := st.Calendar()
	now := time.Now()
	type step struct {
		after int // business minutes after opening
		stage string
	}
	samples := []struct {
		in    ticket.CreateInput
		ago   int // business minutes since opening
		steps []step
		notes []string // first is the reply sent when work starts, then internal notes
		csat  int
		ces   int
		note  string
	}{
		{in: ticket.CreateInput{Type: "incident", Title: "Gestionale fermo per tutta la sede di Bologna", Requester: "Federica Conti", Category: "Applicazioni", Priority: 1, Assignee: "Omar Haddad",
			Description: "Da circa tre ore nessuno della sede di Bologna riesce ad accedere al gestionale: compare un errore di timeout. Gli ordini sono fermi, è urgente.",
			Fields: map[string]string{"channel": "phone", "service": "Gestionale", "ci": "SRV-DB-01", "impact": "1", "urgency": "1", "affectedUsers": "40", "group": "Applicazioni", "level": "L2",
				"symptoms": "Timeout in apertura del gestionale per tutti gli utenti della sede"}},
			ago: 205, steps: []step{{10, "triage"}, {45, "major"}}, notes: []string{
				"Buongiorno Federica, abbiamo preso in carico la segnalazione con priorità massima. Vi aggiorniamo entro 30 minuti.",
				"Il pool di connessioni del database del gestionale è saturo dopo il rilascio di ieri sera. Valuto il rollback con il fornitore."}},
		{in: ticket.CreateInput{Type: "incident", Title: "La VPN non si connette da stamattina", Requester: "Anna Rossi",
			Description: "Buongiorno, da stamattina io e due colleghi non riusciamo a collegarci alla VPN: errore di autenticazione. Ieri sera abbiamo cambiato la password. Potete aiutarci? Urgente, grazie.",
			Fields:      map[string]string{"channel": "email"}},
			ago: 55},
		{in: ticket.CreateInput{Type: "incident", Title: "Teams: nessun audio nelle riunioni", Requester: "Stefano Moretti", Category: "Email e collaborazione", Priority: 2, Assignee: "Irene Vitale",
			Description: "Nelle riunioni Teams non sento gli altri partecipanti, mentre loro sentono me. Ho già provato a cambiare cuffie.",
			Fields:      map[string]string{"channel": "portal", "service": "Microsoft Teams", "impact": "3", "urgency": "1", "group": "Sicurezza"}},
			ago: 410, steps: []step{{30, "triage"}}},
		{in: ticket.CreateInput{Type: "request", Title: "Accesso alla cartella condivisa Commerciale", Requester: "Chiara Fontana", Category: "Accessi e account",
			Description: "Vorrei l'accesso in lettura alla cartella condivisa del team Commerciale per preparare il report trimestrale.",
			Fields:      map[string]string{"channel": "portal"}},
			ago: 25},
		{in: ticket.CreateInput{Type: "incident", Title: "La stampante del secondo piano stampa pagine bianche", Requester: "Luigi Neri", Category: "Stampanti", Priority: 2, Assignee: "Luca Bassi",
			Description: "Dopo aver cambiato il toner la stampante esce solo bianca.",
			Fields: map[string]string{"channel": "phone", "ci": "PRN-2P-01", "impact": "2", "urgency": "2", "group": "Service Desk", "level": "L1",
				"symptoms": "Pagine bianche dopo il cambio del toner compatibile"}},
			ago: 545, steps: []step{{40, "triage"}, {60, "diagnosis"}, {90, "investigation"}}, notes: []string{
				"Buongiorno, passo in giornata a controllare la stampante.",
				"Toner compatibile non riconosciuto: ordinato l'originale, arriva domani."}},
		{in: ticket.CreateInput{Type: "incident", Title: "Wi-Fi molto lento in sala riunioni", Requester: "Elena Ricci", Category: "Rete e VPN", Assignee: "Marta Colombo",
			Description: "In sala riunioni grande il Wi-Fi è lentissimo, le videochiamate si bloccano. Nelle altre stanze va bene.",
			Fields:      map[string]string{"channel": "portal", "impact": "2", "urgency": "3", "group": "Reti"}},
			ago: 1390, steps: []step{{60, "triage"}}},
		{in: ticket.CreateInput{Type: "incident", Title: "Outlook chiede la password di continuo", Requester: "Giulia Bianchi", Category: "Email e collaborazione", Assignee: "Irene Vitale",
			Description: "Da lunedì Outlook mi chiede la password ogni mezz'ora. Ho già riavviato il PC.",
			Fields: map[string]string{"channel": "email", "impact": "3", "urgency": "2", "group": "Sicurezza", "symptoms": "Richiesta continua di credenziali in Outlook",
				"infoRequested": "Chiesto alla richiedente se succede anche da webmail"}},
			ago: 720, steps: []step{{20, "triage"}, {40, "diagnosis"}, {600, "waiting"}}, notes: []string{
				"Buongiorno Giulia, può dirci se il problema si presenta anche da webmail? Restiamo in attesa per procedere."}},
		{in: ticket.CreateInput{Type: "request", Title: "Nuovo laptop per assunzione del 2 dicembre", Requester: "Marco Verdi", Category: "Postazioni di lavoro", Priority: 4, Assignee: "Luca Bassi",
			Description: "Vorrei richiedere un portatile per la nuova collega che inizia il 2 dicembre, con Office e accesso al gestionale.",
			Fields: map[string]string{"channel": "portal", "catalogItem": "hardware", "beneficiary": "Nuova collega dell'ufficio acquisti", "quantity": "1",
				"justification": "Nuova assunzione", "location": "Sede di Padova"}},
			ago: 900},
		{in: ticket.CreateInput{Type: "incident", Title: "Sospetta email di phishing da finto corriere", Requester: "Davide Galli", Category: "Sicurezza", Priority: 1, Assignee: "Irene Vitale",
			Description: "Ho ricevuto un'email da un corriere con un allegato zip. Non l'ho aperto ma due colleghi forse sì.",
			Fields: map[string]string{"channel": "email", "impact": "1", "urgency": "1", "group": "Sicurezza", "symptoms": "Email di phishing con allegato zip",
				"resolutionCode": "solved", "resolution": "Mittente bloccato, caselle ripulite, password dei due colleghi cambiate"}},
			ago: 1300, steps: []step{{5, "triage"}, {20, "major"}, {95, "resolved"}}, csat: 5, ces: 1, note: "Intervento rapidissimo, grazie!"},
		{in: ticket.CreateInput{Type: "incident", Title: "Monitor esterno non rilevato dopo l'aggiornamento", Requester: "Paolo Gallo", Category: "Postazioni di lavoro", Assignee: "Luca Bassi",
			Description: "Dopo l'aggiornamento di Windows il secondo monitor non viene più rilevato.",
			Fields: map[string]string{"channel": "portal", "impact": "3", "urgency": "2", "group": "Service Desk", "symptoms": "Driver video sostituito dall'aggiornamento",
				"resolutionCode": "solved", "resolution": "Reinstallato il driver del produttore"}},
			ago: 1700, steps: []step{{60, "triage"}, {120, "diagnosis"}, {300, "investigation"}, {520, "resolved"}}, csat: 5, ces: 2, note: "Risolto in fretta, grazie!"},
		{in: ticket.CreateInput{Type: "incident", Title: "Account bloccato dopo troppi tentativi", Requester: "Sara Lombardi", Category: "Accessi e account", Priority: 2, Assignee: "Irene Vitale",
			Description: "Il mio account è bloccato, non riesco più ad accedere al PC. Di nuovo!",
			Fields: map[string]string{"channel": "phone", "impact": "3", "urgency": "1", "group": "Sicurezza", "symptoms": "Blocco dopo tentativi da un vecchio telefono",
				"resolutionCode": "solved", "resolution": "Rimosso l'account dal vecchio telefono e sbloccato"}},
			ago: 2100, steps: []step{{30, "triage"}, {50, "diagnosis"}, {70, "investigation"}, {120, "resolved"}, {200, "investigation"}, {280, "resolved"}, {300, "closed"}}, csat: 3, ces: 5, note: "Ho dovuto chiamare due volte."},
		{in: ticket.CreateInput{Type: "request", Title: "Licenza Acrobat Pro per l'ufficio legale", Requester: "Andrea Marino", Category: "Applicazioni", Priority: 4, Assignee: "Omar Haddad",
			Description: "Vorrei richiedere due licenze di Acrobat Pro per l'ufficio legale, quando potete.",
			Fields: map[string]string{"channel": "email", "catalogItem": "software", "approvalRequired": "no", "quantity": "2", "group": "Applicazioni",
				"resolutionCode": "fulfilled", "fulfillmentNotes": "Due licenze assegnate dal portale del fornitore"}},
			ago: 2500, steps: []step{{200, "fulfillment"}, {1400, "fulfilled"}, {1500, "closed"}}, csat: 4, ces: 3},
		{in: ticket.CreateInput{Type: "problem", Title: "Timeout ricorrenti del gestionale dopo i rilasci serali", Category: "Applicazioni", Priority: 2, Assignee: "Omar Haddad",
			Description: "Terzo blocco del gestionale in un mese, sempre dopo un rilascio serale del fornitore. Collegato all'incident della sede di Bologna. Workaround: riavvio del pool di connessioni. Causa probabile: parametro max_connections ridotto dal fornitore.",
			Fields: map[string]string{"source": "reactive", "service": "Gestionale", "ci": "SRV-DB-01", "impact": "1", "urgency": "2", "group": "Applicazioni",
				"rcaMethod": "5why", "rootCause": "Il fornitore riduce max_connections a ogni rilascio serale", "workaround": "Riavvio del pool di connessioni", "knownError": "yes"}},
			ago: 180, steps: []step{{10, "triage"}, {15, "analysis"}, {120, "known_error"}}},
		{in: ticket.CreateInput{Type: "change", Title: "Ripristino del parametro max_connections del gestionale", Category: "Applicazioni", Priority: 2, Assignee: "Omar Haddad",
			Description: "Riportare max_connections a 400 sul database del gestionale. Rischio basso, rollback in 5 minuti. Finestra: stasera alle 20.",
			Fields: map[string]string{"changeType": "normal", "reason": "Rimuove la causa dei timeout ricorrenti del gestionale", "service": "Gestionale", "ci": "SRV-DB-01",
				"impact": "2", "risk": "low", "implementationPlan": "Impostare max_connections = 400 e riavviare il servizio", "rollbackPlan": "Ripristinare il valore precedente (5 minuti)",
				"plannedStart": time.Now().Format("2006-01-02") + "T20:00", "plannedEnd": time.Now().Format("2006-01-02") + "T20:30", "implementer": "Omar Haddad"}},
			ago: 90, steps: []step{{10, "assessment"}, {40, "approval"}, {70, "scheduled"}}},
	}
	for _, s := range samples {
		opened := businessBefore(cal, now, s.ago)
		at := func(after int) *ticket.Service {
			c := *svc
			t := cal.AddBusinessMinutes(opened, after)
			c.Now = func() time.Time { return t }
			return &c
		}
		t, err := at(0).Create(ctx, DemoTenantID, actor, s.in)
		if err != nil {
			return err
		}
		for i, st := range s.steps {
			stage := st.stage
			// The service desk takes charge in triage; the demo history is
			// written quietly, without starting the process actions again.
			in := ticket.UpdateInput{Stage: &stage, Take: i == 0 && t.Type != ticket.TypeChange}
			if _, err := at(st.after).Update(ticket.Quiet(ctx), DemoTenantID, s.in.Assignee, t.ID, in); err != nil {
				return fmt.Errorf("seed %s to %s: %w", t.Key, stage, err)
			}
		}
		for i, n := range s.notes {
			kind, after := "reply", 12
			if i > 0 {
				kind, after = "note", 25+i*20
			}
			if len(s.steps) > 0 {
				after += s.steps[0].after
			}
			if _, err := at(after).AddComment(ctx, DemoTenantID, s.in.Assignee, t.ID, ticket.CommentInput{Kind: kind, Body: n}); err != nil {
				return err
			}
		}
		if s.csat > 0 {
			csat, ces := s.csat, s.ces
			if _, err := svc.SubmitSurvey(ctx, DemoTenantID, t.ID, ticket.Survey{CSAT: &csat, CES: &ces, Comment: s.note}); err != nil {
				return err
			}
			// Measure the tone of the thread so the XLA has its third signal.
			if _, err := svc.Suggest(ctx, DemoTenantID, t.ID); err != nil {
				return err
			}
		}
	}
	// The ready "richiesta asset aziendale" rule, as a draft: the service
	// request process already asks the manager's approval by catalog item.
	tpl := automation.AssetRequest("Giulia Ferri", "giulia.ferri@example.com", "Postazioni di lavoro")
	if _, err := auto.Save(ctx, DemoTenantID, actor, automation.Automation{Name: tpl.Name, Enabled: false, Graph: tpl.Graph}); err != nil {
		return err
	}
	slog.Info("demo tenant seeded", "tenant", DemoTenantID, "tickets", len(samples))
	return nil
}

// businessBefore returns the instant `minutes` working minutes before now.
func businessBefore(cal sla.Calendar, now time.Time, minutes int) time.Time {
	t := now.Truncate(time.Minute)
	for left := minutes; left > 0; {
		prev := t.Add(-time.Minute)
		if cal.BusinessMinutes(prev, t) == 1 {
			left--
		}
		t = prev
		if now.Sub(t) > 90*24*time.Hour {
			break
		}
	}
	return t
}
