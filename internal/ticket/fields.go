package ticket

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Field kinds. Values are always stored as text: "yes"/"no" for booleans,
// digits for numbers, ISO dates, ticket codes for references.
const (
	KindText     = "text"
	KindTextarea = "textarea"
	KindSelect   = "select"
	KindBool     = "bool"
	KindNumber   = "number"
	KindDate     = "date"
	KindDateTime = "datetime"
	KindGroup    = "group"   // a support group (team of the directory)
	KindPerson   = "person"  // an agent of the directory
	KindTicket   = "ticket"  // one ticket code, e.g. PRB-12
	KindTickets  = "tickets" // ticket codes separated by commas
	KindSystem   = "system"  // set by the platform, read only
)

// Option is one choice of a select field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	// Approval marks catalog items that need the manager's approval.
	Approval bool `json:"approval,omitempty"`
}

// FieldDef is one ITIL field of a ticket type.
type FieldDef struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Help    string   `json:"help,omitempty"`
	Options []Option `json:"options,omitempty"`
	// Mode limits the field to one workflow model; empty means both.
	Mode string `json:"mode,omitempty"`
}

func f(key, label, kind, help string, opts ...Option) FieldDef {
	return FieldDef{Key: key, Label: label, Kind: kind, Help: help, Options: opts}
}

func only(mode string, d FieldDef) FieldDef { d.Mode = mode; return d }

func o(v, l string) Option { return Option{Value: v, Label: l} }

var (
	impactOpts  = []Option{o("1", "Alto: un servizio critico o tutta l'organizzazione"), o("2", "Medio: un reparto o un gruppo di utenti"), o("3", "Basso: un solo utente")}
	urgencyOpts = []Option{o("1", "Alta: il lavoro è fermo"), o("2", "Media: il lavoro è rallentato"), o("3", "Bassa: si può attendere")}
	channelOpts = []Option{o("portal", "Portale self-service"), o("email", "Email"), o("phone", "Telefono"), o("event", "Evento di monitoraggio"), o("chat", "Chat"), o("walkin", "Di persona")}
	levelOpts   = []Option{o("L1", "1° livello · Service desk"), o("L2", "2° livello · Specialisti"), o("L3", "3° livello · Fornitori e sviluppo")}
	swarmOpts   = []Option{o("severity", "Severity swarm · impatto alto, tutti subito"), o("dispatch", "Dispatch swarm · chi lo prende"), o("backlog", "Backlog swarm · ticket fermi o complessi")}
)

// CatalogItems is the service catalog offered for service requests. Items
// marked Approval need the manager's approval before fulfilment.
var CatalogItems = []Option{
	{Value: "hardware", Label: "Nuovo hardware (PC, monitor, telefono)", Approval: true},
	{Value: "software", Label: "Installazione o licenza software", Approval: true},
	{Value: "access", Label: "Accesso a sistemi, cartelle o applicazioni", Approval: true},
	{Value: "onboarding", Label: "Nuovo dipendente (onboarding)", Approval: true},
	{Value: "offboarding", Label: "Uscita di un dipendente (offboarding)", Approval: true},
	{Value: "password", Label: "Reset password o sblocco account"},
	{Value: "info", Label: "Richiesta di informazioni o supporto"},
	{Value: "other", Label: "Altra richiesta"},
}

var catalog = map[string][]FieldDef{
	TypeIncident: {
		f("channel", "Canale di ingresso", KindSelect, "Da dove è arrivata la segnalazione", channelOpts...),
		f("contact", "Recapito del richiedente", KindText, "Telefono o interno per richiamare"),
		f("service", "Servizio impattato", KindText, "Il servizio di business coinvolto, es. Gestionale"),
		f("ci", "Configuration item", KindText, "Il componente della CMDB, es. SRV-DB-01"),
		f("impact", "Impatto", KindSelect, "Quanto è esteso il disservizio", impactOpts...),
		f("urgency", "Urgenza", KindSelect, "Quanto in fretta serve la soluzione", urgencyOpts...),
		f("affectedUsers", "Utenti coinvolti", KindNumber, ""),
		f("major", "Major incident", KindBool, "Impatto alto e urgenza alta lo segnano in automatico"),
		only(ModeITIL, f("group", "Gruppo di supporto", KindGroup, "Il gruppo a cui è assegnato")),
		only(ModeITIL, f("level", "Livello di supporto", KindSelect, "", levelOpts...)),
		only(ModeSwarming, f("swarmType", "Tipo di sciame", KindSelect, "Come lo sciame si organizza", swarmOpts...)),
		only(ModeSwarming, f("skills", "Competenze richieste", KindText, "Le competenze da coinvolgere nello sciame")),
		f("symptoms", "Sintomi e diagnosi", KindTextarea, "Cosa si vede, cosa è stato verificato"),
		f("escalationReason", "Motivo dell'escalation", KindTextarea, "Perché serve il 2° o 3° livello"),
		f("infoRequested", "Informazioni richieste", KindTextarea, "Cosa manca e a chi è stato chiesto"),
		f("workaround", "Workaround applicato", KindTextarea, ""),
		f("problem", "Problem collegato", KindTicket, "Codice del problem, es. PRB-12"),
		f("resolutionCode", "Codice di chiusura", KindSelect, "",
			o("solved", "Risolto in modo definitivo"), o("workaround", "Risolto con workaround"), o("notReproducible", "Non riproducibile"),
			o("userError", "Errore dell'utente"), o("duplicate", "Duplicato"), o("cancelled", "Annullato dal richiedente")),
		f("resolution", "Soluzione applicata", KindTextarea, "Cosa è stato fatto per ripristinare il servizio"),
	},
	TypeRequest: {
		f("channel", "Canale di ingresso", KindSelect, "", channelOpts...),
		f("catalogItem", "Elemento del catalogo", KindSelect, "Cosa viene richiesto", CatalogItems...),
		f("beneficiary", "Beneficiario", KindText, "Per chi è la richiesta, se non per il richiedente"),
		f("neededBy", "Necessario entro", KindDate, ""),
		f("quantity", "Quantità", KindNumber, ""),
		f("justification", "Motivazione di business", KindTextarea, "Perché serve"),
		f("costCenter", "Centro di costo", KindText, ""),
		f("location", "Sede di consegna", KindText, ""),
		f("approvalRequired", "Richiede approvazione", KindBool, "Lo decide l'elemento del catalogo; si può cambiare"),
		only(ModeITIL, f("group", "Gruppo di evasione", KindGroup, "")),
		only(ModeSwarming, f("skills", "Competenze richieste", KindText, "")),
		f("fulfillmentNotes", "Note di evasione", KindTextarea, "Cosa è stato consegnato o configurato"),
		f("resolutionCode", "Esito", KindSelect, "",
			o("fulfilled", "Evasa"), o("partial", "Evasa in parte"), o("rejected", "Respinta"), o("cancelled", "Annullata dal richiedente")),
	},
	TypeProblem: {
		f("source", "Origine", KindSelect, "",
			o("reactive", "Reattiva: da uno o più incident"), o("proactive", "Proattiva: dall'analisi dei trend"), o("event", "Evento di monitoraggio")),
		f("incidents", "Incident collegati", KindTickets, "Codici separati da virgola, es. INC-3, INC-8"),
		f("service", "Servizio impattato", KindText, ""),
		f("ci", "Configuration item", KindText, ""),
		f("impact", "Impatto", KindSelect, "", impactOpts...),
		f("urgency", "Urgenza", KindSelect, "", urgencyOpts...),
		only(ModeITIL, f("group", "Gruppo di analisi", KindGroup, "")),
		only(ModeSwarming, f("swarmType", "Tipo di sciame", KindSelect, "", swarmOpts...)),
		only(ModeSwarming, f("skills", "Competenze richieste", KindText, "")),
		f("rcaMethod", "Metodo di analisi", KindSelect, "",
			o("5why", "5 perché"), o("ishikawa", "Diagramma di Ishikawa"), o("kepner", "Kepner-Tregoe"), o("faultTree", "Albero dei guasti"), o("timeline", "Analisi cronologica")),
		f("rootCause", "Causa radice", KindTextarea, ""),
		f("workaround", "Workaround", KindTextarea, "Come aggirare il problema finché non c'è la soluzione"),
		f("knownError", "Errore noto (KEDB)", KindBool, "Registrato nel database degli errori noti"),
		f("change", "Change collegato", KindTicket, "Codice del change, es. CHG-4"),
		f("resolution", "Soluzione definitiva", KindTextarea, ""),
		f("lessons", "Lezioni apprese", KindTextarea, ""),
	},
	TypeChange: {
		f("changeType", "Tipo di change", KindSelect, "",
			o("standard", "Standard: pre-approvato, a basso rischio"), o("normal", "Normale: valutato e approvato"), o("emergency", "Emergenza: da attuare subito")),
		f("reason", "Motivazione", KindTextarea, "Perché serve il change e cosa succede se non si fa"),
		f("service", "Servizio impattato", KindText, ""),
		f("ci", "Configuration item", KindText, ""),
		f("impact", "Impatto", KindSelect, "", impactOpts...),
		f("risk", "Rischio", KindSelect, "", o("low", "Basso"), o("medium", "Medio"), o("high", "Alto")),
		f("implementationPlan", "Piano di implementazione", KindTextarea, ""),
		f("rollbackPlan", "Piano di rollback", KindTextarea, "Come tornare indietro se qualcosa va storto"),
		f("testPlan", "Piano di test", KindTextarea, ""),
		f("downtime", "Fermo del servizio", KindBool, ""),
		only(ModeITIL, f("changeAuthority", "Autorità di approvazione", KindSelect, "Dipende dal tipo di change",
			o("manager", "Change manager"), o("cab", "CAB"), o("ecab", "ECAB (emergenza)"))),
		only(ModeITIL, f("cabDate", "Data del CAB", KindDate, "")),
		only(ModeSwarming, f("peerReviewer", "Revisore tra pari", KindPerson, "Il collega che approva al posto del CAB")),
		f("plannedStart", "Inizio finestra", KindDateTime, ""),
		f("plannedEnd", "Fine finestra", KindDateTime, ""),
		f("implementer", "Implementatore", KindPerson, ""),
		f("problem", "Problem collegato", KindTicket, ""),
		f("outcome", "Esito", KindSelect, "",
			o("success", "Riuscito"), o("partial", "Riuscito in parte"), o("failed", "Fallito"), o("rolledBack", "Annullato con rollback")),
		f("pir", "Revisione post implementazione", KindTextarea, "Esito, problemi riscontrati, lezioni apprese"),
	},
}

// systemFields are written by the platform, never by a person.
var systemFields = map[string]FieldDef{
	"acknowledgedBy": f("acknowledgedBy", "Preso in carico da", KindSystem, ""),
	"acknowledgedAt": f("acknowledgedAt", "Preso in carico il", KindSystem, ""),
	"origin":         f("origin", "Aperto da", KindSystem, ""),
}

// Fields returns the ITIL fields of a ticket type in a workflow model.
func Fields(typ, mode string) []FieldDef {
	out := []FieldDef{}
	for _, d := range catalog[typ] {
		if d.Mode == "" || d.Mode == mode {
			out = append(out, d)
		}
	}
	return out
}

func fieldDef(typ, key string) (FieldDef, bool) {
	for _, d := range catalog[typ] {
		if d.Key == key {
			return d, true
		}
	}
	d, ok := systemFields[key]
	return d, ok
}

var (
	ticketRef  = regexp.MustCompile(`^(INC|REQ|PRB|CHG)-\d{1,12}$`)
	numberRe   = regexp.MustCompile(`^\d{1,9}$`)
	dateLayout = "2006-01-02"
)

// cleanField validates one value written by a person and returns it in its
// stored form.
func cleanField(typ, key, value string, extra ...FieldDef) (string, error) {
	d, ok := fieldDef(typ, key)
	for _, e := range extra {
		if !ok && e.Key == key {
			d, ok = e, true
		}
	}
	if !ok && strings.HasPrefix(key, "x_") && strings.TrimSpace(value) == "" {
		// A value of a field removed since can always be cleared.
		return "", nil
	}
	if !ok || d.Kind == KindSystem {
		return "", ValidationError{fmt.Sprintf("il campo %q non esiste per questo tipo di ticket", key)}
	}
	v := strings.TrimSpace(value)
	if v == "" {
		return "", nil
	}
	bad := func(what string) error { return ValidationError{fmt.Sprintf("%s: %s", d.Label, what)} }
	switch d.Kind {
	case KindText, KindGroup, KindPerson:
		if len([]rune(v)) > 300 {
			return "", bad("massimo 300 caratteri")
		}
	case KindTextarea:
		if len([]rune(v)) > 10000 {
			return "", bad("massimo 10.000 caratteri")
		}
	case KindSelect:
		for _, op := range d.Options {
			if op.Value == v {
				return v, nil
			}
		}
		return "", bad("valore non previsto")
	case KindBool:
		switch strings.ToLower(v) {
		case "yes", "true", "si", "sì", "1":
			return "yes", nil
		case "no", "false", "0":
			return "no", nil
		}
		return "", bad("usa sì o no")
	case KindNumber:
		if !numberRe.MatchString(v) {
			return "", bad("deve essere un numero intero")
		}
		n, _ := strconv.Atoi(v)
		return strconv.Itoa(n), nil
	case KindDate:
		if _, err := time.Parse(dateLayout, v); err != nil {
			return "", bad("data non valida (AAAA-MM-GG)")
		}
	case KindDateTime:
		if _, err := time.Parse("2006-01-02T15:04", v); err != nil {
			if _, err2 := time.Parse(time.RFC3339, v); err2 != nil {
				return "", bad("data e ora non valide")
			}
		}
	case KindTicket:
		v = strings.ToUpper(v)
		if !ticketRef.MatchString(v) {
			return "", bad("usa un codice come PRB-12")
		}
	case KindTickets:
		parts := []string{}
		for _, p := range strings.Split(v, ",") {
			p = strings.ToUpper(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			if !ticketRef.MatchString(p) {
				return "", bad(fmt.Sprintf("%q non è un codice di ticket", p))
			}
			parts = append(parts, p)
		}
		v = strings.Join(parts, ", ")
	}
	return v, nil
}

// MergeFields validates changes and applies them to the current values; an
// empty value removes the field. It returns the merged fields.
// Extra are the tenant's own fields of the type.
func MergeFields(typ string, cur, in map[string]string, extra ...FieldDef) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range cur {
		out[k] = v
	}
	if len(in) > 60 {
		return nil, ValidationError{"troppi campi in una sola modifica"}
	}
	for k, v := range in {
		clean, err := cleanField(typ, k, v, extra...)
		if err != nil {
			return nil, err
		}
		if clean == "" {
			delete(out, k)
		} else {
			out[k] = clean
		}
	}
	return out, nil
}

// PriorityMatrix is the ITIL priority of an impact and an urgency (1 high,
// 3 low): P1 critical to P4 low.
func PriorityMatrix(impact, urgency int) int {
	switch s := impact + urgency; {
	case s <= 2:
		return 1
	case s == 3:
		return 2
	case s == 4:
		return 3
	default:
		return 4
	}
}

// derive fills the values ITIL computes from others: the priority from
// impact and urgency, a major incident when both are high, the approval
// authority of a change and whether a catalog item needs approval. Changed
// tells which inputs were just written, so a person's own choice of a
// derived value is kept.
func derive(typ string, fields map[string]string, changed map[string]bool) (priority int) {
	im, _ := strconv.Atoi(fields["impact"])
	ur, _ := strconv.Atoi(fields["urgency"])
	if (typ == TypeIncident || typ == TypeProblem) && im > 0 && ur > 0 {
		priority = PriorityMatrix(im, ur)
		if typ == TypeIncident && (changed["impact"] || changed["urgency"]) && !changed["major"] {
			if im == 1 && ur == 1 {
				fields["major"] = "yes"
			} else if fields["major"] == "yes" && !changed["major"] {
				delete(fields, "major")
			}
		}
	}
	if typ == TypeChange && changed["changeType"] && !changed["changeAuthority"] {
		switch fields["changeType"] {
		case "standard":
			fields["changeAuthority"] = "manager"
		case "normal":
			fields["changeAuthority"] = "cab"
		case "emergency":
			fields["changeAuthority"] = "ecab"
		}
	}
	if typ == TypeRequest && changed["catalogItem"] && !changed["approvalRequired"] {
		for _, it := range CatalogItems {
			if it.Value == fields["catalogItem"] {
				if it.Approval {
					fields["approvalRequired"] = "yes"
				} else {
					fields["approvalRequired"] = "no"
				}
			}
		}
	}
	return priority
}
