# 0012. Monorepo

- Stato: accettata
- Data: 2026-11-28

## Contesto

Con tre sviluppatori una modifica end-to-end non deve richiedere più repository.

## Decisione

Un solo repository con backend (`cmd/`, `internal/`), frontend (`web/`), contratto API (`api/`), documentazione (`docs/`) e deploy (`deploy/`, `Dockerfile`).

## Alternative considerate

- Repository separati per backend, frontend e documentazione

## Conseguenze

- Positive: Un solo PR per modifiche end-to-end, CI unica.
- Negative: La CI deve restare veloce: i job si attivano per percorso quando il repository cresce.
