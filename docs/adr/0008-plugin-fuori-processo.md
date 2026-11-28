# 0008. Plugin fuori processo

- Stato: accettata
- Data: 2026-11-28

## Contesto

L'ecosistema di integrazioni deve crescere senza mettere a rischio stabilità e sicurezza del core.

## Decisione

I plugin sono servizi esterni che usano API, webhook e un manifest dichiarativo dei permessi. Nessun codice di terzi gira nel processo principale fino alla 2.x.

## Alternative considerate

- Plugin in-process (Go plugin, script incorporati)

## Conseguenze

- Positive: Isolamento, sicurezza e libertà di licenza per i plugin.
- Negative: Latenza di rete per le integrazioni; serve una buona documentazione dei webhook.
