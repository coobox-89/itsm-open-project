package main

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/cmdb"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/kb"
)

// seedModules fills the CMDB, the asset register and the knowledge base of
// the demo tenant with fictional data, once: it runs also on a demo tenant
// whose tickets were created before these modules existed, and links the
// records to the tickets they belong to.
func seedModules(ctx context.Context, pool *pgxpool.Pool, cm *cmdb.Service, k *kb.Service) error {
	var n int
	if err := db.InTenant(ctx, pool, DemoTenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM configuration_items) + (SELECT count(*) FROM kb_articles) + (SELECT count(*) FROM assets)`).Scan(&n)
	}); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	const actor = "seed"

	cis := []cmdb.CI{
		{Name: "Gestionale", Type: "service", Criticality: 1, Owner: "Omar Haddad", SupportGroup: "Applicazioni", Description: "Servizio di business per ordini, magazzino e fatturazione di tutte le sedi.", Attributes: map[string]string{"Orario": "Lun-Ven 7-20", "Utenti": "180"}},
		{Name: "APP-ERP", Type: "application", Criticality: 1, Owner: "Omar Haddad", SupportGroup: "Applicazioni", Description: "Applicazione gestionale del fornitore, rilasci serali concordati.", Attributes: map[string]string{"Versione": "2026.3", "Fornitore": "Fornitore ERP"}},
		{Name: "SRV-APP-01", Type: "server", Criticality: 1, SupportGroup: "Applicazioni", Location: "Data center Padova", Description: "Application server del gestionale.", Attributes: map[string]string{"Sistema operativo": "Ubuntu 24.04", "IP": "10.10.20.11", "CPU": "8 vCPU", "RAM": "32 GB"}},
		{Name: "SRV-DB-01", Type: "database", Criticality: 1, SupportGroup: "Applicazioni", Location: "Data center Padova", Description: "Database PostgreSQL del gestionale.", Attributes: map[string]string{"Motore": "PostgreSQL 15", "IP": "10.10.20.21", "max_connections": "400"}},
		{Name: "ESX-CLUSTER-01", Type: "server", Criticality: 1, SupportGroup: "Reti", Location: "Data center Padova", Description: "Cluster di virtualizzazione a tre nodi.", Attributes: map[string]string{"Nodi": "3", "Hypervisor": "VMware ESXi 8"}},
		{Name: "SAN-01", Type: "storage", Criticality: 1, SupportGroup: "Reti", Location: "Data center Padova", Description: "Storage condiviso del cluster.", Attributes: map[string]string{"Capacità": "40 TB"}},
		{Name: "CORE-SW-01", Type: "network", Criticality: 1, SupportGroup: "Reti", Location: "Data center Padova", Description: "Switch di core della sede principale."},
		{Name: "FW-01", Type: "network", Criticality: 1, SupportGroup: "Reti", Owner: "Marta Colombo", Location: "Data center Padova", Description: "Firewall perimetrale e concentratore VPN.", Attributes: map[string]string{"Modello": "FortiGate 100F", "Firmware": "7.4.5"}},
		{Name: "Accesso remoto VPN", Type: "service", Criticality: 2, Owner: "Marta Colombo", SupportGroup: "Reti", Description: "Accesso da remoto alla rete aziendale con autenticazione a due fattori."},
		{Name: "M365-TENANT", Type: "cloud", Criticality: 1, Owner: "Irene Vitale", SupportGroup: "Sicurezza", Description: "Tenant Microsoft 365 dell'organizzazione.", Attributes: map[string]string{"Licenze": "E3 · 190"}},
		{Name: "Posta elettronica", Type: "service", Criticality: 2, Owner: "Irene Vitale", SupportGroup: "Sicurezza", Description: "Posta, calendari e caselle condivise."},
		{Name: "Microsoft Teams", Type: "service", Criticality: 2, Owner: "Irene Vitale", SupportGroup: "Sicurezza", Description: "Chat, riunioni e telefonia."},
		{Name: "Stampa", Type: "service", Criticality: 3, Owner: "Luca Bassi", SupportGroup: "Service Desk", Description: "Stampa e scansione nelle sedi."},
		{Name: "PRN-2P-01", Type: "printer", Criticality: 4, SupportGroup: "Service Desk", Location: "Sede di Padova · 2° piano", Attributes: map[string]string{"Modello": "HP LaserJet M507", "IP": "10.10.40.52"}},
		{Name: "PRN-1P-01", Type: "printer", Criticality: 4, SupportGroup: "Service Desk", Location: "Sede di Padova · 1° piano", Attributes: map[string]string{"Modello": "HP LaserJet M507", "IP": "10.10.40.51"}},
		{Name: "AP-SALA-GRANDE", Type: "network", Criticality: 3, SupportGroup: "Reti", Location: "Sede di Padova · sala riunioni grande", Description: "Access point Wi-Fi della sala riunioni grande.", Attributes: map[string]string{"Modello": "Aruba AP-515"}},
		{Name: "Wi-Fi aziendale", Type: "service", Criticality: 3, Owner: "Marta Colombo", SupportGroup: "Reti", Description: "Rete senza fili per dipendenti e ospiti."},
		{Name: "SRV-BACKUP-01", Type: "server", Criticality: 2, Status: "maintenance", SupportGroup: "Reti", Location: "Data center Padova", Description: "Server di backup, in manutenzione per la sostituzione dei dischi."},
	}
	ids := map[string]string{}
	for _, c := range cis {
		d, err := cm.SaveCI(ctx, DemoTenantID, actor, c)
		if err != nil {
			return err
		}
		ids[c.Name] = d.ID
	}
	rels := []struct{ src, kind, dst string }{
		{"Gestionale", "depends_on", "APP-ERP"},
		{"APP-ERP", "runs_on", "SRV-APP-01"},
		{"APP-ERP", "depends_on", "SRV-DB-01"},
		{"SRV-APP-01", "hosted_on", "ESX-CLUSTER-01"},
		{"SRV-DB-01", "hosted_on", "ESX-CLUSTER-01"},
		{"ESX-CLUSTER-01", "uses", "SAN-01"},
		{"ESX-CLUSTER-01", "connects_to", "CORE-SW-01"},
		{"Accesso remoto VPN", "depends_on", "FW-01"},
		{"FW-01", "connects_to", "CORE-SW-01"},
		{"Posta elettronica", "uses", "M365-TENANT"},
		{"Microsoft Teams", "uses", "M365-TENANT"},
		{"Stampa", "depends_on", "PRN-2P-01"},
		{"Stampa", "depends_on", "PRN-1P-01"},
		{"PRN-2P-01", "connects_to", "CORE-SW-01"},
		{"PRN-1P-01", "connects_to", "CORE-SW-01"},
		{"Wi-Fi aziendale", "depends_on", "AP-SALA-GRANDE"},
		{"AP-SALA-GRANDE", "connects_to", "CORE-SW-01"},
		{"SRV-BACKUP-01", "uses", "SAN-01"},
	}
	for _, r := range rels {
		if _, err := cm.AddRelation(ctx, DemoTenantID, actor, cmdb.RelationInput{Source: ids[r.src], Target: ids[r.dst], Kind: r.kind}); err != nil {
			return err
		}
	}

	day := func(d int) string { return time.Now().AddDate(0, 0, d).Format("2006-01-02") }
	cost := func(v float64) *float64 { return &v }
	assets := []cmdb.Asset{
		{Name: "Dell Latitude 7440", Category: "laptop", Manufacturer: "Dell", Model: "Latitude 7440", Serial: "DL7440-8F3K2", AssignedTo: "Anna Rossi", Location: "Sede di Padova", Supplier: "Distributore IT Nord", PurchaseDate: day(-420), Cost: cost(1290), WarrantyEnd: day(675)},
		{Name: "Lenovo ThinkPad T14", Category: "laptop", Manufacturer: "Lenovo", Model: "ThinkPad T14 Gen 4", Serial: "LNV-T14-55Q1", AssignedTo: "Federica Conti", Location: "Sede di Bologna", Supplier: "Distributore IT Nord", PurchaseDate: day(-1050), Cost: cost(1180), WarrantyEnd: day(45)},
		{Name: "MacBook Pro 14", Category: "laptop", Manufacturer: "Apple", Model: "MacBook Pro 14 M3", Serial: "C02MBP14Z91", AssignedTo: "Giulia Ferri", Location: "Sede di Padova", Supplier: "Rivenditore Apple", PurchaseDate: day(-300), Cost: cost(2390), WarrantyEnd: day(430)},
		{Name: "Dell Latitude 5540", Category: "laptop", Manufacturer: "Dell", Model: "Latitude 5540", Serial: "DL5540-1AA9", AssignedTo: "Luca Bassi", Location: "Sede di Padova", Supplier: "Distributore IT Nord", PurchaseDate: day(-700), Cost: cost(980), WarrantyEnd: day(30)},
		{Name: "Dell Latitude 5540", Category: "laptop", Manufacturer: "Dell", Model: "Latitude 5540", Serial: "DL5540-1AB4", Location: "Magazzino IT Padova", Supplier: "Distributore IT Nord", PurchaseDate: day(-20), Cost: cost(990), WarrantyEnd: day(1075), Notes: "Pronto per le nuove assunzioni: immagine standard installata."},
		{Name: "Monitor Dell 27\"", Category: "monitor", Manufacturer: "Dell", Model: "U2723QE", Serial: "MON-U27-7731", AssignedTo: "Paolo Gallo", Location: "Sede di Padova", PurchaseDate: day(-500), Cost: cost(540), WarrantyEnd: day(595)},
		{Name: "iPhone 15", Category: "phone", Manufacturer: "Apple", Model: "iPhone 15", Serial: "IPH15-3390X", AssignedTo: "Sara Lombardi", Location: "Sede di Padova", Supplier: "Operatore mobile", PurchaseDate: day(-200), Cost: cost(879), WarrantyEnd: day(530)},
		{Name: "iPhone 12", Category: "phone", Manufacturer: "Apple", Model: "iPhone 12", Serial: "IPH12-1120Q", Status: "retired", Location: "Magazzino IT Padova", PurchaseDate: day(-1500), Cost: cost(799), WarrantyEnd: day(-770), Notes: "Sostituito dall'iPhone 15: dati cancellati, in attesa di smaltimento."},
		{Name: "Server Dell PowerEdge R650 · nodo 1", Category: "server", Manufacturer: "Dell", Model: "PowerEdge R650", Serial: "PE650-NODE1", Location: "Data center Padova", Supplier: "Integratore sistemi", PurchaseDate: day(-900), Cost: cost(11800), WarrantyEnd: day(195), CIID: ids["ESX-CLUSTER-01"], Status: "in_use"},
		{Name: "Firewall FortiGate 100F", Category: "network", Manufacturer: "Fortinet", Model: "FortiGate 100F", Serial: "FG100F-77821", Location: "Data center Padova", Supplier: "Integratore sistemi", PurchaseDate: day(-800), Cost: cost(4200), WarrantyEnd: day(20), CIID: ids["FW-01"], Status: "in_use", Notes: "Rinnovo del supporto FortiCare da ordinare."},
		{Name: "Stampante HP LaserJet M507", Category: "printer", Manufacturer: "HP", Model: "LaserJet M507", Serial: "HPM507-2P01", Location: "Sede di Padova · 2° piano", PurchaseDate: day(-1300), Cost: cost(620), WarrantyEnd: day(-200), CIID: ids["PRN-2P-01"], Status: "in_repair", Notes: "In attesa del toner originale."},
		{Name: "Access point Aruba AP-515", Category: "network", Manufacturer: "Aruba", Model: "AP-515", Serial: "AR515-SG01", Location: "Sede di Padova · sala riunioni grande", PurchaseDate: day(-1100), Cost: cost(690), WarrantyEnd: day(320), CIID: ids["AP-SALA-GRANDE"], Status: "in_use"},
		{Name: "Docking station Dell WD19", Category: "peripheral", Manufacturer: "Dell", Model: "WD19S", Serial: "WD19-66120", Status: "ordered", Supplier: "Distributore IT Nord", Cost: cost(210), Notes: "Ordine per la nuova collega dell'ufficio acquisti."},
	}
	tags := map[string]string{}
	for _, a := range assets {
		d, err := cm.SaveAsset(ctx, DemoTenantID, actor, a)
		if err != nil {
			return err
		}
		tags[a.Serial] = d.ID
	}

	articles := []struct {
		a       kb.Article
		tickets []string // titles of the demo tickets the article solved
	}{
		{a: kb.Article{Title: "VPN: errore di autenticazione dopo il cambio della password", Category: "Rete e VPN", Audience: "public", Tags: []string{"vpn", "password", "mfa"},
			Summary: "Se dopo aver cambiato la password la VPN rifiuta l'accesso, va aggiornata la password salvata nel client.",
			Body: "Il client VPN ricorda la password precedente e continua a usarla: dopo tre tentativi l'account viene bloccato per 15 minuti.\n\n" +
				"Cosa fare\n1. Apri il client VPN e scegli Impostazioni → Connessione aziendale.\n2. Cancella la password salvata e inserisci quella nuova.\n" +
				"3. Conferma il codice dell'app di autenticazione.\n4. Se compare \"account bloccato\", attendi 15 minuti oppure apri un ticket per lo sblocco.\n\n" +
				"Da telefono e tablet aggiorna anche la password della posta, altrimenti i tentativi falliti bloccano di nuovo l'account."},
			tickets: []string{"La VPN non si connette da stamattina"}},
		{a: kb.Article{Title: "Outlook chiede la password di continuo", Category: "Email e collaborazione", Audience: "public", Tags: []string{"outlook", "password", "m365"},
			Summary: "Le richieste continue di credenziali dipendono quasi sempre da credenziali salvate scadute nel Gestore credenziali di Windows.",
			Body: "1. Chiudi Outlook.\n2. Apri Gestore credenziali → Credenziali di Windows.\n3. Rimuovi le voci che iniziano con MicrosoftOffice16 e msteams.\n" +
				"4. Riapri Outlook ed esegui di nuovo l'accesso con l'account aziendale.\n\nSe il problema si presenta anche da webmail, la causa è l'account: apri un ticket indicando l'orario dell'ultima richiesta."},
			tickets: []string{"Outlook chiede la password di continuo"}},
		{a: kb.Article{Title: "Teams: nessun audio nelle riunioni", Category: "Email e collaborazione", Audience: "public", Tags: []string{"teams", "audio", "cuffie"},
			Summary: "Controlla il dispositivo audio scelto in Teams e le autorizzazioni del microfono di Windows.",
			Body: "1. In riunione apri Altro → Impostazioni → Impostazioni del dispositivo.\n2. In Altoparlante scegli le cuffie in uso, non \"Predefinito\".\n" +
				"3. Usa \"Esegui una chiamata di prova\" per verificare.\n4. In Windows apri Impostazioni → Privacy → Microfono e consenti l'accesso alle app desktop.\n\n" +
				"Se l'audio manca solo con le cuffie bluetooth, rimuovi e associa di nuovo il dispositivo."},
			tickets: []string{"Teams: nessun audio nelle riunioni"}},
		{a: kb.Article{Title: "Stampante: pagine bianche dopo il cambio del toner", Category: "Stampanti", Audience: "public", Tags: []string{"stampante", "toner", "hp"},
			Summary: "Le stampanti HP rifiutano alcuni toner compatibili e stampano pagine bianche: usa il toner originale e rimuovi il sigillo.",
			Body: "1. Apri lo sportello e controlla che il nastro sigillante giallo del toner sia stato rimosso.\n2. Verifica sul display il messaggio \"Cartuccia non originale\".\n" +
				"3. In quel caso sostituisci il toner con un originale HP 89A/89X dal magazzino IT.\n4. Stampa una pagina di configurazione per verificare.\n\nNon usare toner compatibili sulle M507: il firmware li blocca."},
			tickets: []string{"La stampante del secondo piano stampa pagine bianche"}},
		{a: kb.Article{Title: "Gestionale: timeout dopo i rilasci serali (errore noto)", Category: "Applicazioni", Audience: "internal", Tags: []string{"gestionale", "errore noto", "database", "workaround"},
			Summary: "Errore noto: il fornitore riduce max_connections a ogni rilascio serale e il pool di connessioni si satura.",
			Body: "Sintomo: timeout in apertura del gestionale per tutti gli utenti, di solito il mattino dopo un rilascio serale.\n\n" +
				"Causa: il rilascio riporta max_connections di SRV-DB-01 a 100.\n\nWorkaround (5 minuti)\n1. Collegati a SRV-APP-01.\n2. Riavvia il servizio del pool di connessioni.\n" +
				"3. Verifica che gli utenti accedano.\n\nSoluzione definitiva: change \"Ripristino del parametro max_connections del gestionale\". Collegare ogni nuovo incident al problem."},
			tickets: []string{"Gestionale fermo per tutta la sede di Bologna", "Timeout ricorrenti del gestionale dopo i rilasci serali"}},
		{a: kb.Article{Title: "Come riconoscere e segnalare un'email di phishing", Category: "Sicurezza", Audience: "public", Tags: []string{"phishing", "sicurezza", "email"},
			Summary: "Mittenti sconosciuti, urgenza e allegati compressi sono i segnali più comuni. Non aprire nulla e segnala subito.",
			Body: "Segnali tipici\n· il mittente imita un corriere, una banca o un collega;\n· il testo mette fretta (\"pacco in giacenza\", \"account sospeso\");\n· allegati .zip, .html o link accorciati.\n\n" +
				"Cosa fare\n1. Non aprire allegati e link.\n2. Usa il pulsante \"Segnala phishing\" di Outlook.\n3. Se hai già aperto l'allegato, scollega il PC dalla rete e chiama subito il service desk."},
			tickets: []string{"Sospetta email di phishing da finto corriere"}},
		{a: kb.Article{Title: "Secondo monitor non rilevato dopo un aggiornamento di Windows", Category: "Postazioni di lavoro", Audience: "public", Tags: []string{"monitor", "driver", "windows"},
			Summary: "Un aggiornamento può sostituire il driver video del produttore: reinstallalo da Software Center.",
			Body:    "1. Premi Win + P e scegli \"Estendi\".\n2. Se il monitor non compare, apri Software Center e installa \"Driver video del produttore\".\n3. Riavvia il PC con il monitor collegato.\n\nSe usi la docking station, aggiorna anche il firmware della docking dallo stesso Software Center."},
			tickets: []string{"Monitor esterno non rilevato dopo l'aggiornamento"}},
		{a: kb.Article{Title: "Sblocco account e reset dell'autenticazione a due fattori", Category: "Accessi e account", Audience: "internal", Tags: []string{"account", "mfa", "sblocco"}, ReviewAt: day(-10),
			Summary: "Procedura del service desk per sbloccare un account e registrare di nuovo il telefono per l'MFA.",
			Body: "1. Verifica l'identità del richiedente con la domanda di sicurezza o la videochiamata.\n2. Nel portale di amministrazione sblocca l'account e controlla i log degli accessi falliti.\n" +
				"3. Se i tentativi arrivano da un vecchio dispositivo, rimuovi le sessioni attive di quel dispositivo.\n4. Per il reset MFA richiedi la nuova registrazione al primo accesso.\n\nAnnota nel ticket il dispositivo che causava i blocchi."},
			tickets: []string{"Account bloccato dopo troppi tentativi"}},
		{a: kb.Article{Title: "Richiedere un nuovo dispositivo o una licenza software", Category: "Postazioni di lavoro", Audience: "public", Status: "draft", Tags: []string{"richiesta", "catalogo"},
			Summary: "Dal portale apri una service request e scegli la voce del catalogo: hardware o software.",
			Body:    "Dal portale scegli Nuovo ticket → Service request e la voce di catalogo. Le richieste di hardware passano dall'approvazione del responsabile."}},
	}
	for _, it := range articles {
		a := it.a
		if a.Status == "" {
			a.Status = "published"
		}
		d, err := k.Save(ctx, DemoTenantID, "Giulia Ferri", a)
		if err != nil {
			return err
		}
		for _, title := range it.tickets {
			if err := linkByTitle(ctx, pool, title, func(id string) error { return k.Link(ctx, DemoTenantID, "Giulia Ferri", id, d.ID) }); err != nil {
				return err
			}
		}
	}
	links := []struct {
		title, kind, id string
	}{
		{"Gestionale fermo per tutta la sede di Bologna", cmdb.LinkCI, ids["Gestionale"]},
		{"La VPN non si connette da stamattina", cmdb.LinkCI, ids["Accesso remoto VPN"]},
		{"La VPN non si connette da stamattina", cmdb.LinkAsset, tags["DL7440-8F3K2"]},
		{"Teams: nessun audio nelle riunioni", cmdb.LinkCI, ids["Microsoft Teams"]},
		{"Wi-Fi molto lento in sala riunioni", cmdb.LinkCI, ids["AP-SALA-GRANDE"]},
		{"Outlook chiede la password di continuo", cmdb.LinkCI, ids["Posta elettronica"]},
		{"Monitor esterno non rilevato dopo l'aggiornamento", cmdb.LinkAsset, tags["MON-U27-7731"]},
		{"La stampante del secondo piano stampa pagine bianche", cmdb.LinkAsset, tags["HPM507-2P01"]},
		{"Account bloccato dopo troppi tentativi", cmdb.LinkAsset, tags["IPH15-3390X"]},
		{"Nuovo laptop per assunzione del 2 dicembre", cmdb.LinkAsset, tags["DL5540-1AB4"]},
	}
	for _, l := range links {
		if err := linkByTitle(ctx, pool, l.title, func(id string) error { return cm.Link(ctx, DemoTenantID, "Giulia Ferri", id, l.kind, l.id) }); err != nil {
			return err
		}
	}
	// The tickets that name a CI in their ITIL card are linked to it.
	if err := db.InTenant(ctx, pool, DemoTenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO ticket_cis (tenant_id, ticket_id, ci_id, linked_by)
			SELECT t.tenant_id, t.id, c.id, 'Scheda ITIL' FROM tickets t JOIN configuration_items c ON lower(c.name) = lower(t.fields->>'ci')
			ON CONFLICT DO NOTHING`)
		return err
	}); err != nil {
		return err
	}
	slog.Info("demo CMDB, assets and knowledge base seeded", "cis", len(cis), "assets", len(assets), "articles", len(articles))
	return nil
}

// linkByTitle runs link for each demo ticket with the given title.
func linkByTitle(ctx context.Context, pool *pgxpool.Pool, title string, link func(id string) error) error {
	ids := []string{}
	err := db.InTenant(ctx, pool, DemoTenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM tickets WHERE lower(title) = $1`, strings.ToLower(title))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := link(id); err != nil {
			return err
		}
	}
	return nil
}
