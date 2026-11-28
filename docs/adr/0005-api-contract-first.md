# 0005. API contract-first con OpenAPI 3.1

- Stato: accettata
- Data: 2026-11-28

## Contesto

Integratori, MSP e la nostra UI devono usare le stesse API.

## Decisione

Il contratto è `api/openapi.yaml` (OpenAPI 3.1). La UI usa solo API pubbliche versionate (`/api/v1`). I client e i tipi TypeScript verranno generati dal contratto.

## Alternative considerate

- GraphQL come API principale

## Conseguenze

- Positive: Strumenti maturi, generazione dei client, semplicità per gli integratori.
- Negative: Il contratto va aggiornato insieme al codice; la CI ne verificherà la validità.
