# Alveo

Open-source ITSM platform built for MSPs and Italian organisations: ticketing, SLA and experience (XLA) tracking, a built-in assistant that works with the model provider you choose, a CMDB with impact analysis, asset management and a knowledge base. Contracts, vendors and projects are on the roadmap. Runs On-Prem or as SaaS from the same code.

[Versione italiana](README.md)

> Status: pre-alpha, heading for the MVP. Do not use it in production yet.

## Quick start

```sh
docker compose up --build
```

Open http://localhost:8080. Compose starts PostgreSQL, runs migrations, creates a demo tenant with sample tickets and enables the demo accounts.

## Features in this slice

- Tickets with ITIL workflows: incidents, service requests, problems and changes, each with its own stages and allowed moves, enforced by the server. Incidents and service requests follow either ITIL base (first and second level) or swarming (a swarm of experts led by an owner, no tiers).
- No-code custom workflows: a visual node editor links a trigger (ticket opened or stage changed, by type and category), yes/no conditions and real actions: approval by email and in-app notification (the flow continues on the approved or rejected branch), email, notification, stage, priority or category change, assignment and internal note. Approvers answer from the email link without signing in, or in the app. Emails go out through SMTP (`ITSM_SMTP_HOST`, `ITSM_SMTP_PORT`, `ITSM_SMTP_USER`, `ITSM_SMTP_PASSWORD`, `ITSM_SMTP_FROM`), through an HTTPS email API where SMTP ports are blocked (`ITSM_MAIL_API` = `brevo` or `resend`, `ITSM_MAIL_API_KEY`, `ITSM_MAIL_FROM`; it wins over SMTP when set), or stay in the admin outbox.
- Built-in communications: requesters get the receipt, every public reply and the resolution with the survey; assignees get assignments, requester replies and SLA warnings and breaches (in-app and by email, switchable per audience). Workflows can also start on assignment, reply, SLA at risk and SLA breached.
- Access follows the directory: every active person signs in with their role, deactivating a person revokes access at once, invites and "forgot password" send a link to choose the password. Each person can have a manager who approves their requests.
- A ticket list built for large volumes: server-side paging and accent-insensitive search, view and type filters, sorting and saved views, personal or shared with the whole team.
- Help desk for MSPs: customer companies with their email domains (a ticket takes the company from the requester or the domain), free tags with rename and merge, files on tickets and messages (image previews, 15 MB per file), links between tickets (related, parent, child) and merging of duplicates, which moves messages, files and links and closes the duplicate. Groups stay the directory teams.
- Canned responses with placeholders, inserted with a click or by typing `::keyword`; macros that change stage, priority, category, assignee and tags in one click and can reply or add a note; general or per-team signatures added to replies.
- Incoming email: IMAP (TLS or STARTTLS) and Microsoft 365 (Graph, app credentials) mailboxes read every two minutes. A new message opens a ticket with the sender, the text cleaned from HTML and the attachments; a reply with the ticket code in the subject joins the conversation without the quoted part. Filters ignore or classify, new senders join the directory as requesters, auto-replies and already read messages are skipped, and every email read is logged. Passwords are stored encrypted with `ITSM_ENCRYPTION_KEY`.
- Teamwork on a ticket: `@name` in a reply or note notifies the colleague (bell and email) and makes them follow the ticket; any staff member can follow a ticket and get every message, stage change and assignment in the bell. When a colleague has the same ticket open, or is writing a reply, a banner says so to avoid answering twice.
- Checklists: steps to tick on a ticket, with who did them and when; reusable templates applied with a click or added automatically to new tickets of a type and category.
- Time worked: agents log time on a ticket (for example `1h30`), billable or not, with a day and a note; the time report sums it by ticket, company and person for a period and downloads as CSV for billing.
- Idle-ticket workflows: a workflow can start when an open ticket has not changed for a number of hours (by type, category and stage), to chase, reassign or close it.
- Integrations: webhooks signed with HMAC-SHA256 (`X-Alveo-Event`, `X-Alveo-Timestamp`, `X-Alveo-Signature`) on opening, stage change, assignment, messages and SLA, with a test call, a delivery log and secret rotation; private network addresses are refused unless `ITSM_WEBHOOK_ALLOW_PRIVATE=true`. API tokens (`alv_…`) with the agent or admin role and an expiry, for monitoring, RMM and scripts.
- Two-step sign-in: an authenticator app code (TOTP) after the password, Google, Microsoft or GitHub, with 8 recovery codes; an admin can reset it for someone who lost their phone. Needs `ITSM_ENCRYPTION_KEY`.
- Privacy (GDPR): download everything kept about a person as JSON (access and portability) and apply the right to be forgotten: name and email become an anonymous label in tickets, messages, time, approvals and emails, while the tickets stay for statistics. Retention deletes, every hour, closed tickets and email logs older than the chosen period.
- AI agents in workflows: the "AI agent" step classifies the ticket (category and priority), writes a summary or a draft reply as a note, replies to the requester or follows free instructions; the "AI decision" step answers a yes/no question about the ticket and the flow follows the answer. The result is available as `{{ai.answer}}` and every call is in the AI decision log.
- AI writing and search: the reply editor improves, fixes, shortens, changes the tone of or translates the text (with undo); one click summarises the conversation. Each ticket shows similar tickets with their resolution, by meaning with the provider's embeddings where PostgreSQL has pgvector (for example Supabase), otherwise by shared words through the full-text index.
- MCP server: assistants and agents that speak the Model Context Protocol connect to `/api/v1/mcp` with an API token to search and read tickets, find similar tickets and articles, open tickets, write notes or replies and change stage, priority or assignee.
- SLA on an Italian business calendar (Mon-Fri 9-18 Europe/Rome, national holidays excluded); "pending" pauses the clock.
- SLA plans per contract: a customer with a different contract (24/7, Saturdays, tighter targets) gets its own plan with hours, closing days, targets per priority and an end date; tickets of its companies are measured on that calendar and show which plan they follow.
- Custom fields: short or long text, a list of choices, yes/no, number or date, for all ticket types or some; they appear in the forms after the ITIL fields, are validated by the server and reach webhooks and the API.
- Service desk report: tickets opened, resolved, still open and past SLA in a period, with the average resolution time and the time worked, by team, person, company, category or type; downloads as CSV.
- Monitoring alarms: Zabbix, Prometheus Alertmanager (in its own format), Nagios, PRTG or a script send alarms to `/api/v1/alarms` with an API token. The first opens an incident with a priority from the severity, repeats add a note to the same ticket and the recovery resolves it along its workflow.
- XLA score (0-100) from CSAT, CES and message sentiment.
- Assistant with OpenAI, Anthropic, Mistral, Ollama or any OpenAI-compatible endpoint, or no model at all (local rules). Personal data is masked before it reaches an external provider; every suggestion and the agent's decision are logged.
- Multi-tenancy enforced by PostgreSQL Row-Level Security; append-only, hash-chained audit log.

## Development

Requirements: Go 1.26+, Node.js 22+, PostgreSQL 16. See the Italian README for commands, or run `make help`. Browser tests live in `e2e/` (Playwright) and run in CI on every pull request; the API contract is `api/openapi.yaml`, served at `/api/v1/openapi.yaml` and checked against the router by the tests.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Every commit needs a DCO sign-off (`git commit -s`). Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## License

[GNU Affero General Public License v3.0](LICENSE). Name and logo use is covered by [TRADEMARKS.md](TRADEMARKS.md).
