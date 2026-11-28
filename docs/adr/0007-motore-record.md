# 0007. Motore record: colonne tipizzate e JSONB

- Stato: accettata
- Data: 2026-11-28

## Contesto

Gli MSP vogliono campi personalizzati senza codice, ma i report devono restare veloci.

## Decisione

I campi core sono colonne tipizzate; i campi personalizzati vivono in una colonna JSONB indicizzata (GIN e indici di espressione creati quando un campo diventa filtro).

## Alternative considerate

- EAV
- Tabelle generate a runtime

## Conseguenze

- Positive: Bilancia flessibilità e prestazioni.
- Negative: Report complessi su JSONB possono essere lenti; data warehouse opzionale in 2.x.
