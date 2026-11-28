# 0002. Go per il backend, React + TypeScript per il frontend

- Stato: accettata
- Data: 2026-11-28

## Contesto

Serve un backend veloce, facile da distribuire e un frontend con un ecosistema ampio.

## Decisione

Backend in Go (versione minima 1.26). Frontend in React + TypeScript con Vite e Tailwind CSS, compilato e incorporato nel binario (`web/embed.go`).

## Alternative considerate

- TypeScript/NestJS
- Python/Django

## Conseguenze

- Positive: Binario unico senza runtime da installare, buone prestazioni, tipizzazione forte su entrambi i lati.
- Negative: Due linguaggi nel repository; i tipi condivisi verranno generati da OpenAPI (ADR 0005).
