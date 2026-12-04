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
- A ticket list built for large volumes: server-side paging and accent-insensitive search, view and type filters, sorting and per-person saved views.
- SLA on an Italian business calendar (Mon-Fri 9-18 Europe/Rome, national holidays excluded); "pending" pauses the clock.
- XLA score (0-100) from CSAT, CES and message sentiment.
- Assistant with OpenAI, Anthropic, Mistral, Ollama or any OpenAI-compatible endpoint, or no model at all (local rules). Personal data is masked before it reaches an external provider; every suggestion and the agent's decision are logged.
- Multi-tenancy enforced by PostgreSQL Row-Level Security; append-only, hash-chained audit log.

## Development

Requirements: Go 1.26+, Node.js 22+, PostgreSQL 16. See the Italian README for commands, or run `make help`. Browser tests live in `e2e/` (Playwright) and run in CI on every pull request; the API contract is `api/openapi.yaml`, served at `/api/v1/openapi.yaml` and checked against the router by the tests.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Every commit needs a DCO sign-off (`git commit -s`). Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## License

[GNU Affero General Public License v3.0](LICENSE). Name and logo use is covered by [TRADEMARKS.md](TRADEMARKS.md).
