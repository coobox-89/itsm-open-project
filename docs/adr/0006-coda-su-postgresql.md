# 0006. Coda job ed eventi su PostgreSQL

- Stato: accettata
- Data: 2026-11-28

## Contesto

Servono job in background (SLA, email, notifiche, AI) senza introdurre un broker.

## Decisione

Job ed eventi su PostgreSQL con River e pattern outbox. Nel primo slice il worker è un ciclo periodico (scansione SLA ogni 30 secondi); River entra quando arrivano i job di email e notifiche.

## Alternative considerate

- Kafka
- RabbitMQ
- NATS subito

## Conseguenze

- Positive: Nessun broker in più; transazioni coerenti tra dati e job.
- Negative: NATS resta un'opzione per la scala.
