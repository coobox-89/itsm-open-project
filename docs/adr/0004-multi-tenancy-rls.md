# 0004. Multi-tenancy con tenant_id e Row-Level Security

- Stato: accettata
- Data: 2026-11-28

## Contesto

Il SaaS ospita molti clienti (MSP e loro clienti) nello stesso database; l'isolamento non può dipendere solo dal codice applicativo.

## Decisione

Ogni tabella di dominio ha `tenant_id` con policy RLS attiva e forzata (`FORCE ROW LEVEL SECURITY`). Ogni transazione applicativa esegue `SET LOCAL ROLE itsm_app` e imposta `app.tenant_id`; il ruolo `itsm_app` non può aggirare le policy. Le operazioni di piattaforma (creazione tenant, scansione dei tenant da parte del worker) usano il ruolo proprietario. Un database dedicato per tenant resta un'opzione per i clienti che lo richiedono.

## Alternative considerate

- Schema per tenant
- Database per tenant come unica modalità

## Conseguenze

- Positive: Isolamento garantito dal database, operatività semplice, migrazioni uniche.
- Negative: Ogni nuova tabella deve avere la policy: il test `TestTenantIsolation` lo verifica per i ticket e va esteso per ogni modulo.
