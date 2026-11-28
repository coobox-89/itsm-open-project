# 0001. Modular monolith in un solo binario Go

- Stato: accettata
- Data: 2026-11-28

## Contesto

Il team è di tre sviluppatori e il prodotto deve girare sia On-Prem sia SaaS con poco sforzo operativo.

## Decisione

Un solo binario Go (`cmd/itsm`) con modalità `api`, `worker`, `all`. Il codice è diviso in moduli sotto `internal/` con confini espliciti: un modulo usa un altro solo tramite i suoi tipi e funzioni esportati, mai le tabelle o i dettagli interni.

## Alternative considerate

- Microservizi dal primo giorno

## Conseguenze

- Positive: Un solo artefatto da compilare, testare e distribuire; i confini permettono di estrarre servizi più avanti.
- Negative: Serve disciplina nelle revisioni per non creare dipendenze circolari tra moduli.
