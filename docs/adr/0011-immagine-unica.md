# 0011. Un'unica immagine container per On-Prem e SaaS

- Stato: accettata
- Data: 2026-11-28

## Contesto

On-Prem e SaaS devono avere le stesse funzioni.

## Decisione

Una sola immagine (Dockerfile multi-stage, base distroless, utente non root), firmata al rilascio. Le differenze tra On-Prem e SaaS sono solo di configurazione.

## Alternative considerate

- Build separate per On-Prem e SaaS

## Conseguenze

- Positive: Parità di funzioni garantita, una sola pipeline di rilascio.
- Negative: Le funzioni solo-SaaS (fatturazione, provisioning) vanno tenute fuori dal core o dietro configurazione.
