# 0009. AI Gateway unico e multi-provider

- Stato: accettata
- Data: 2026-11-28

## Contesto

Le funzioni AI devono funzionare con OpenAI, Anthropic, Mistral, Ollama e modelli open-weight, anche senza alcun provider, nel rispetto del GDPR e dell'AI Act.

## Decisione

Un unico gateway (`internal/ai`) è l'unico punto di accesso ai modelli. Adapter: API compatibile OpenAI (OpenAI, Mistral, Ollama, endpoint compatibili) e Anthropic Messages. Per i provider esterni i dati personali (email, IBAN, codice fiscale, partita IVA, telefono, IP) vengono sostituiti da segnaposto prima dell'invio e ripristinati nella risposta. Ogni chiamata è registrata in `ai_interactions` con versione del prompt e decisione dell'operatore. Senza provider, o se il provider fallisce, si usano regole locali.

## Alternative considerate

- SDK di un solo provider
- Framework generici di orchestrazione

## Conseguenze

- Positive: Zero lock-in, controllo su redazione dei dati, log e costi.
- Negative: La redazione per l'italiano va misurata con dati sintetici; i prompt sono versionati nel codice.
