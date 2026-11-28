# 0010. Dipendenze solo con licenze compatibili AGPL

- Stato: accettata
- Data: 2026-11-28

## Contesto

Il progetto è AGPL-3.0; una dipendenza incompatibile crea un rischio legale.

## Decisione

Sono ammesse solo dipendenze con licenze compatibili (MIT, BSD, Apache-2.0, MPL-2.0, ISC, LGPL, GPL/AGPL). Escluse SSPL, BUSL ed Elastic License. La verifica sarà automatica in CI.

## Alternative considerate

- Valutazione manuale caso per caso

## Conseguenze

- Positive: Coerenza open source, nessuna sorpresa per chi adotta il prodotto.
- Negative: Alcune librerie popolari non sono utilizzabili.
