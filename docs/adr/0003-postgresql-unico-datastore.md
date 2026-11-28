# 0003. PostgreSQL come unico datastore obbligatorio

- Stato: accettata
- Data: 2026-11-28

## Contesto

Ogni componente in più pesa sull'installazione On-Prem e sui costi SaaS.

## Decisione

PostgreSQL 16 è l'unico servizio obbligatorio: dati, coda dei job, ricerca full-text e vettori (pgvector). Valkey, OpenSearch e NATS restano estensioni opzionali per la scala.

## Alternative considerate

- MySQL
- MongoDB
- OpenSearch obbligatorio

## Conseguenze

- Positive: Meno componenti da installare, aggiornare e monitorare.
- Negative: PostgreSQL svolge molti ruoli: servono test di carico (obiettivo 1M ticket dalla 0.6).
