# Contribuire

Grazie per l'interesse. Questa guida spiega come proporre modifiche.

## Developer Certificate of Origin (DCO)

Non chiediamo di firmare un CLA. Ogni commit deve invece contenere il sign-off del [Developer Certificate of Origin 1.1](https://developercertificate.org/), con cui dichiari di avere il diritto di contribuire quel codice sotto la licenza del progetto (AGPL-3.0):

```
Signed-off-by: Nome Cognome <email@esempio.it>
```

Aggiungilo automaticamente con `git commit -s`. La CI blocca le pull request con commit senza sign-off. Per correggere l'ultimo commit: `git commit --amend -s --no-edit`.

## Flusso di lavoro

1. Per modifiche non banali apri prima una issue e descrivi il problema.
2. Crea un branch dal `main` del tuo fork.
3. Scrivi test per il comportamento nuovo o corretto.
4. Esegui `make lint test` (e `make test-integration` se tocchi database o API).
5. Apri una pull request compilando il template.

Le decisioni architetturali rilevanti richiedono una ADR in `docs/adr` (vedi [docs/adr/README.md](docs/adr/README.md)).

## Stile del codice

- Go: `gofmt`, `go vet`; errori restituiti, non ignorati; niente panic nel codice applicativo.
- Ogni nuova tabella con dati di un cliente deve avere `tenant_id` e la policy RLS `tenant_isolation`, con un test di isolamento.
- Frontend: TypeScript in modalità strict; testi dell'interfaccia in italiano, chiari e senza gergo.
- Commit: messaggio all'imperativo, prima riga entro 72 caratteri (es. `sla: escludi la Pasquetta dal calendario`).

## Dipendenze

Solo licenze compatibili con AGPL-3.0 (MIT, BSD, Apache-2.0, MPL-2.0, ISC, LGPL, GPL). Non sono accettate SSPL, BUSL o Elastic License (ADR 0010).

## Comportamento

Partecipando accetti il [Codice di condotta](CODE_OF_CONDUCT.md).
