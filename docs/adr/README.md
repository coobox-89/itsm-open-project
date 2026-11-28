# Architecture Decision Records

Ogni decisione architetturale rilevante è registrata qui nel formato [MADR](https://adr.github.io/madr/).
Una ADR accettata non si modifica: si scrive una nuova ADR che la sostituisce.

| ADR | Titolo | Stato |
|-----|--------|-------|
| [0001](0001-modular-monolith.md) | Modular monolith in un solo binario Go | accettata |
| [0002](0002-go-e-react.md) | Go per il backend, React + TypeScript per il frontend | accettata |
| [0003](0003-postgresql-unico-datastore.md) | PostgreSQL come unico datastore obbligatorio | accettata |
| [0004](0004-multi-tenancy-rls.md) | Multi-tenancy con tenant_id e Row-Level Security | accettata |
| [0005](0005-api-contract-first.md) | API contract-first con OpenAPI 3.1 | accettata |
| [0006](0006-coda-su-postgresql.md) | Coda job ed eventi su PostgreSQL | accettata |
| [0007](0007-motore-record.md) | Motore record: colonne tipizzate e JSONB | accettata |
| [0008](0008-plugin-fuori-processo.md) | Plugin fuori processo | accettata |
| [0009](0009-ai-gateway.md) | AI Gateway unico e multi-provider | accettata |
| [0010](0010-licenze-dipendenze.md) | Dipendenze solo con licenze compatibili AGPL | accettata |
| [0011](0011-immagine-unica.md) | Un'unica immagine container per On-Prem e SaaS | accettata |
| [0012](0012-monorepo.md) | Monorepo | accettata |

Per proporre una nuova ADR copia [template.md](template.md) con il numero successivo e apri una pull request.
