# Alveo

Alveo è una piattaforma ITSM open source, pensata per MSP e aziende italiane: ticketing, SLA ed esperienza (XLA), assistente integrato con il provider che scegli, CMDB, asset e knowledge base; in arrivo contratti, fornitori e progetti. Gira On-Prem o in SaaS con lo stesso codice.

[English version](README.en.md)

> Stato: pre-alpha, verso l'MVP. Non usarlo ancora in produzione.

## Cosa fa oggi

- **Ticket con workflow ITIL**: incident (INC), service request (REQ), problem (PRB) e change (CHG), ciascuno con le sue fasi e i passaggi consentiti, verificati dal server. Per incident e service request si sceglie il modello: **ITIL base** (primo e secondo livello) o **Swarming** (uno sciame di esperti guidato da un owner, senza livelli).
- **Workflow personalizzati, senza codice**: in Configurazione → Workflow un editor visuale a nodi collega un avvio (ticket aperto o cambio di fase, per tipo e categoria), condizioni sì/no e azioni reali: approvazione con email e notifica (il flusso prosegue sul ramo Approvata o Respinta), email, notifica in app, cambio di fase, priorità o categoria, assegnazione, nota interna. Chi approva risponde dal link dell'email, senza accedere, o dalla pagina Approvazioni. Pronto il modello "Richiesta asset aziendale"; ogni esecuzione è registrata passo per passo sul workflow e sul ticket.
- **Comunicazioni automatiche**: senza disegnare nulla il richiedente riceve la conferma di apertura, ogni risposta pubblica e la risoluzione con il questionario; l'assegnatario riceve i ticket assegnati, le risposte del richiedente e gli SLA a rischio o scaduti (campanella ed email, disattivabili per richiedenti e agenti dalla console). I workflow possono partire anche da assegnazione, risposta, SLA a rischio e SLA scaduto.
- **Approvazione del responsabile**: ogni persona in rubrica può avere un responsabile, che approva le sue richieste nei processi; senza responsabile decide il primo amministratore. Se un workflow chiede un'approvazione che il processo ha già chiesto, segue quella risposta invece di mandare una seconda richiesta.
- **Lista per grandi volumi**: paginazione e ricerca sul server, senza accenti, filtri per vista e per tipo, ordinamenti e viste salvate per persona o condivise con tutto il team.
- **Help desk per MSP**: aziende clienti con i loro domini email (il ticket prende l'azienda dal richiedente o dal dominio), tag liberi con rinomina e unione, file allegati a ticket e messaggi (anteprima immagini, 15 MB per file), collegamenti tra ticket (collegato, padre, figlio) e unione dei duplicati, che sposta messaggi, file e collegamenti e chiude il doppione. I gruppi restano i team della rubrica.
- **Risposte pronte, macro e firme**: testi con segnaposto inseriti con un clic o scrivendo `::parola`; macro che con un clic cambiano fase, priorità, categoria, assegnatario e tag e possono rispondere o lasciare una nota; firme generali o per team aggiunte alle risposte.
- **Email in arrivo**: caselle IMAP (TLS o STARTTLS) e Microsoft 365 (Graph, credenziali dell'app) lette ogni due minuti. Un messaggio nuovo apre un ticket con mittente, testo ripulito dall'HTML e allegati; una risposta con il codice del ticket nell'oggetto si aggiunge alla conversazione senza la parte citata. Filtri per ignorare o classificare, mittenti nuovi aggiunti in rubrica come richiedenti, risposte automatiche e messaggi già letti scartati, registro di ogni email letta. Le password si salvano cifrate con `ITSM_ENCRYPTION_KEY`.
- **Lavoro di squadra sul ticket**: `@nome` in un messaggio o in una nota avvisa il collega (campanella ed email) e glielo fa seguire; chiunque dello staff può seguire un ticket e riceve nella campanella ogni messaggio, cambio di fase o assegnazione. Se un collega ha lo stesso ticket aperto, o sta scrivendo una risposta, compare un avviso per non rispondere in due.
- **Checklist**: punti da spuntare sul ticket, con chi li ha fatti e quando; modelli riutilizzabili da applicare con un clic o da aggiungere da soli ai nuovi ticket di un tipo e di una categoria.
- **Tempo lavorato**: sul ticket si registra il tempo (per esempio `1h30`), fatturabile o no, con giorno e nota; il report "Tempo lavorato" lo somma per ticket, azienda e persona nel periodo scelto e si scarica in CSV per la fatturazione.
- **Workflow su ticket fermi**: un workflow può partire quando un ticket aperto resta senza modifiche per un certo numero di ore (filtri per tipo, categoria e fase), per sollecitare, riassegnare o chiudere.
- **Integrazioni**: webhook firmati con HMAC-SHA256 (intestazioni `X-Alveo-Event`, `X-Alveo-Timestamp`, `X-Alveo-Signature`) su apertura, cambio di fase, assegnazione, messaggi e SLA, con prova, registro delle consegne e rinnovo del segreto; gli indirizzi di rete privata sono rifiutati. Token API (`alv_…`) con ruolo di agente o amministratore e scadenza, per monitoraggio, RMM e script.
- **Verifica in due passaggi**: codice di un'app di autenticazione (TOTP) dopo password, Google, Microsoft o GitHub, con 8 codici di recupero; l'amministratore la azzera a chi ha perso il telefono. Serve `ITSM_ENCRYPTION_KEY`.
- **Privacy (GDPR)**: per ogni persona si scaricano in JSON i dati conservati (accesso e portabilità) e si applica il diritto all'oblio: nome ed email diventano un'etichetta anonima in ticket, messaggi, tempo, approvazioni ed email, i ticket restano per le statistiche. La conservazione elimina da sola, ogni ora, i ticket chiusi e il registro delle email più vecchi del periodo scelto.
- **SLA su calendario lavorativo**: lun-ven 9-18 Europe/Rome, festività nazionali italiane e Pasquetta escluse; lo stato "In attesa" ferma il tempo. Stati: in tempo, a rischio (dall'80%), scaduto, in pausa, rispettato.
- **Piani SLA per contratto**: un cliente con un contratto diverso (H24, sabato compreso, obiettivi più stretti) ha il suo piano con orari, giorni di chiusura, obiettivi per priorità e scadenza; i ticket delle sue aziende si misurano su quel calendario e il ticket mostra quale piano segue.
- **Campi personalizzati**: testo, testo lungo, elenco di scelte, sì/no, numero o data, per tutti i tipi di ticket o solo per alcuni; compaiono nei moduli dopo i campi ITIL, sono validati dal server e passano a webhook e API.
- **Report del service desk**: ticket aperti, risolti, ancora aperti e fuori SLA nel periodo, con risoluzione media e tempo lavorato, per team, persona, azienda, categoria o tipo; si scarica in CSV.
- **Allarmi dal monitoraggio**: Zabbix, Prometheus Alertmanager (nel suo formato), Nagios, PRTG o uno script mandano gli allarmi a `/api/v1/alarms` con un token API. Il primo apre un incident con priorità dalla gravità, le ripetizioni aggiungono una nota allo stesso ticket e il rientro lo risolve seguendo il suo workflow.
- **XLA**: punteggio 0-100 che combina soddisfazione (CSAT 1-5), sforzo percepito (CES 1-7) e tono dei messaggi; ogni riapertura pesa sul punteggio.
- **Assistente**: sintesi, categoria, priorità e bozza di risposta. Funziona con OpenAI, Anthropic, Mistral, Ollama o qualsiasi endpoint compatibile OpenAI, oppure senza alcun modello (regole locali). Verso i provider esterni i dati personali (email, IBAN, codice fiscale, partita IVA, telefono, IP) vengono mascherati. Ogni suggerimento e la decisione dell'operatore (accettato, modificato, scartato) sono registrati.
- **Agenti AI nei workflow**: il passo "Agente AI" classifica il ticket (categoria e priorità), scrive un riassunto o una bozza di risposta in nota, risponde al richiedente o esegue istruzioni libere; il passo "Decisione AI" risponde sì o no a una domanda sul ticket e il flusso segue la risposta. Il risultato resta in `{{ai.answer}}` per i passi successivi e ogni chiamata è nel registro delle decisioni AI.
- **Scrittura e ricerca con l'AI**: nell'editor delle risposte si migliora, corregge, accorcia, cambia tono o traduce il testo (con annulla); un clic riassume la conversazione per chi prende in carico il ticket. Sul ticket compaiono i ticket simili con la soluzione applicata: per significato, con gli embedding del provider, dove PostgreSQL ha pgvector (per esempio Supabase); altrimenti per parole in comune con l'indice full-text.
- **Server MCP**: assistenti e agenti AI compatibili con il Model Context Protocol si collegano a `/api/v1/mcp` con un token API e possono cercare e leggere ticket, trovare ticket simili e articoli, aprire ticket, scrivere note o risposte e cambiare fase, priorità o assegnatario.
- **CMDB**: configuration item (servizi di business, applicazioni, server, database, rete, storage, cloud…) con stato, ambiente, criticità, owner, gruppo di supporto e attributi liberi; relazioni "dipende da", "gira su", "è ospitato su", "usa", "è collegato a" e **analisi d'impatto**: per ogni elemento cosa si ferma se si guasta (fino a 6 livelli) e da cosa dipende. Il CI scritto nella scheda ITIL del ticket viene collegato da solo; sul ticket si vedono i servizi impattati e gli altri ticket aperti sullo stesso elemento.
- **Asset management**: registro di dispositivi e apparati con codice automatico (AST-00001), seriale univoco, assegnatario, sede, fornitore, costo, garanzia (in scadenza entro 60 giorni o scaduta) e collegamento al CI; stati da ordinato a smaltito e storico di ogni assegnazione, restituzione, riparazione e spostamento. Il richiedente indica il suo dispositivo quando apre un ticket.
- **Knowledge base**: articoli interni o pubblici con bozze, pubblicazione, archivio, data di revisione e versioni; ricerca full-text in italiano, voto "ti è stato utile?" (uno per persona). Gli articoli vengono suggeriti sul ticket dal suo testo e al richiedente mentre scrive un nuovo ticket; un clic li porta nella risposta o nella nota, e dalla soluzione di un ticket nasce un articolo già collegato.
- **Multi-tenant** con Row-Level Security di PostgreSQL e **audit log** append-only a catena di hash.

## Avvio rapido con Docker

```sh
docker compose up --build
```

Apri http://localhost:8080. Il compose avvia PostgreSQL, applica le migrazioni, crea un tenant demo con ticket di esempio e abilita gli account demo: dalla pagina di accesso entri come amministratore, agente o richiedente senza password.

## Accesso e ruoli

Ci si registra con email e password (Argon2id) oppure con Google, Microsoft o GitHub. Chi si registra crea il proprio spazio di lavoro e ne diventa amministratore; una persona può appartenere a più spazi di lavoro. Le sessioni sono token firmati di 8 ore, revocati subito all'uscita o quando si toglie una persona dallo spazio di lavoro.

L'accesso segue la rubrica (Console admin → Persone e ruoli): ogni persona attiva entra nello spazio di lavoro con il suo ruolo, un cambio di ruolo vale dalla richiesta successiva e disattivare una persona le toglie subito l'accesso. L'amministratore invia l'invito con un clic: la persona riceve un link (valido 7 giorni) per scegliere la password, oppure entra con Google, Microsoft o GitHub usando lo stesso indirizzo. Dalla pagina di accesso "Password dimenticata?" manda un link valido un'ora (serve l'invio email configurato). Lo spazio di lavoro tiene sempre almeno un amministratore attivo.

| Ruolo | Cosa può fare |
|-------|---------------|
| Amministratore | tutto, compresa la console di amministrazione |
| Agente | tutti i ticket, assegnazioni, note interne, assistente |
| Richiedente | apre ticket per sé, vede solo i propri e risponde; non vede le note interne |

| Variabile | Valori |
|-----------|--------|
| `ITSM_PUBLIC_URL` | indirizzo pubblico, es. `https://alveo.example.com` (su Render si usa `RENDER_EXTERNAL_URL`) |
| `ITSM_SESSION_SECRET` | segreto di almeno 32 caratteri che firma le sessioni (se manca si usa `ITSM_ENCRYPTION_KEY`) |
| `ITSM_SIGNUP` | `false` per chiudere la registrazione di nuovi spazi di lavoro |
| `ITSM_OAUTH_GOOGLE_CLIENT_ID`, `ITSM_OAUTH_GOOGLE_CLIENT_SECRET` | app OAuth di Google Cloud |
| `ITSM_OAUTH_MICROSOFT_CLIENT_ID`, `ITSM_OAUTH_MICROSOFT_CLIENT_SECRET` | app registrata in Microsoft Entra (account aziendali e personali) |
| `ITSM_OAUTH_GITHUB_CLIENT_ID`, `ITSM_OAUTH_GITHUB_CLIENT_SECRET` | OAuth App di GitHub |
| `ITSM_DEV_AUTH` | `true` per gli account demo senza password: solo demo e sviluppo |
| `ITSM_WEBHOOK_ALLOW_PRIVATE` | `true` per permettere webhook verso indirizzi di rete privata (solo installazioni interne) |
| `ITSM_AUTH_RATE_LIMIT` | tentativi di accesso al minuto per indirizzo (default 20); si alza solo per i test |
| `ITSM_SMTP_HOST`, `ITSM_SMTP_PORT` | server SMTP per le email dei workflow (porta default 587, STARTTLS se offerto); senza host le email restano leggibili in Console admin → Posta in uscita |
| `ITSM_SMTP_USER`, `ITSM_SMTP_PASSWORD`, `ITSM_SMTP_FROM` | credenziali e mittente (default l'utente) |
| `ITSM_MAIL_API`, `ITSM_MAIL_API_KEY`, `ITSM_MAIL_FROM` | in alternativa a SMTP, invio via API HTTPS: `brevo` (default) o `resend`, la chiave API e il mittente (`Alveo <noreply@tuodominio.it>`). Serve dove le porte SMTP sono bloccate, per esempio sul piano gratuito di Render; se impostata ha la precedenza su SMTP |

L'URL di ritorno da registrare presso ogni provider è `<ITSM_PUBLIC_URL>/api/v1/auth/oauth/<provider>/callback`, con `google`, `microsoft` o `github`. Il pulsante di un provider compare solo quando le sue due variabili sono impostate.

## Assistente AI

Ogni organizzazione collega i propri provider con la propria chiave API da **Console admin → Assistente**: OpenAI, Anthropic, Google Gemini, Mistral, DeepSeek, OpenRouter, Groq, Together AI, Fireworks AI, xAI, Ollama e qualsiasi endpoint compatibile OpenAI (vLLM, LM Studio, TGI). Le chiavi sono cifrate sul server (AES-256-GCM) con `ITSM_ENCRYPTION_KEY` e non tornano mai all'interfaccia, che ne mostra solo le ultime 4 cifre.

| Variabile | Valori |
|-----------|--------|
| `ITSM_ENCRYPTION_KEY` | segreto di almeno 32 caratteri; va conservato con i backup del database |
| `ITSM_AI_ALLOW_PRIVATE_URLS` | `true` per collegare server di modelli su indirizzi privati (on-prem) |

In alternativa si può impostare un provider predefinito per tutta l'installazione:

| Variabile | Valori |
|-----------|--------|
| `ITSM_AI_PROVIDER` | `none`, `openai`, `anthropic`, `gemini`, `mistral`, `deepseek`, `openrouter`, `groq`, `together_ai`, `fireworks_ai`, `xai`, `ollama`, `openai-compatible` |
| `ITSM_AI_API_KEY` | chiave del provider (non serve per Ollama) |
| `ITSM_AI_MODEL` | nome del modello |
| `ITSM_AI_BASE_URL` | endpoint, obbligatorio per `ollama` e `openai-compatible` |

## Sviluppo

Requisiti: Go 1.26+, Node.js 22+, PostgreSQL 16.

```sh
make web            # compila il frontend in web/dist
make build          # compila il binario bin/itsm (frontend incluso)
export ITSM_DATABASE_URL=postgres://itsm:itsm@localhost:5432/itsm?sslmode=disable
./bin/itsm seed     # migrazioni + tenant demo
ITSM_DEV_AUTH=true ./bin/itsm all
```

Per il frontend con ricaricamento automatico: `cd web && npm run dev` (fa da proxy verso l'API su :8080).

Test:

```sh
make test                 # test unitari
make test-integration     # richiede ITSM_TEST_DATABASE_URL
make lint                 # gofmt, go vet, typecheck del frontend
make test-e2e             # test nel browser con Playwright, su un server avviato con i dati demo
```

I test end-to-end (`e2e/`) girano in CI a ogni pull request su un database nuovo: accesso e ruoli, ricerca, assistente, lista, workflow ITIL e Swarming, workflow personalizzati con approvazione da app e da email, desktop e mobile. Per lanciarli in locale avvia il server con `ITSM_DEV_AUTH=true ITSM_SEED_DEMO=true ITSM_AUTH_RATE_LIMIT=1000` su un database vuoto; `E2E_BASE_URL` indica l'indirizzo (default `http://localhost:8090`).

Il contratto delle API è in `api/openapi.yaml` ed è servito su `/api/v1/openapi.yaml`; un test verifica che ogni rotta sia documentata e che ogni operazione documentata esista.

### Demo online

La demo pubblica gira come un unico servizio (API, worker e frontend nella stessa immagine) collegato a un PostgreSQL gestito. `render.yaml` descrive il servizio: basta impostare `ITSM_DATABASE_URL`. Con `ITSM_SEED_DEMO=true` al primo avvio vengono creati organizzazione, categorie, persone e ticket di esempio, tutti fittizi.

## Struttura

```
cmd/itsm          binario unico: all | api | worker | migrate | seed
internal/sla      calendario lavorativo italiano e motore SLA
internal/xla      punteggio di esperienza
internal/ai       gateway multi-provider, mascheramento dati, regole locali
internal/ticket   dominio ticket
internal/automation workflow personalizzati: grafo, esecuzione, approvazioni, notifiche
internal/mail     invio email via SMTP o API HTTPS (Brevo, Resend)
internal/webhook  webhook firmati verso altri sistemi
internal/admin    configurazione, rubrica, privacy e conservazione dei dati
internal/db       connessione, migrazioni, RLS, audit
internal/httpapi  API REST /api/v1
internal/worker   job in background (scadenze SLA, ticket fermi, conservazione)
web               frontend React + TypeScript
api/openapi.yaml  contratto delle API
docs/adr          decisioni architetturali
```

## Contribuire

Leggi [CONTRIBUTING.md](CONTRIBUTING.md). Ogni commit richiede il sign-off DCO (`git commit -s`).
Vulnerabilità: segui [SECURITY.md](SECURITY.md), non aprire issue pubbliche.

## Licenza

[GNU Affero General Public License v3.0](LICENSE). Il nome e il logo del progetto sono regolati da [TRADEMARKS.md](TRADEMARKS.md).
