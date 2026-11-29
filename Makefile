BIN := bin/itsm

.PHONY: help web build test test-integration test-e2e lint run

help: ## Mostra i comandi disponibili
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-18s %s\n", $$1, $$2}'

web: ## Compila il frontend in web/dist
	cd web && npm ci && npm run build

build: web ## Compila il binario con il frontend incluso
	CGO_ENABLED=0 go build -trimpath -o $(BIN) ./cmd/itsm

test: ## Test unitari
	go test ./...

test-integration: ## Test con PostgreSQL (richiede ITSM_TEST_DATABASE_URL)
	@test -n "$$ITSM_TEST_DATABASE_URL" || (echo "imposta ITSM_TEST_DATABASE_URL" && exit 1)
	go test -count=1 ./...

test-e2e: ## Test end-to-end nel browser (server avviato con ITSM_DEV_AUTH=true e dati demo)
	cd e2e && npm ci && npx playwright test

lint: ## gofmt, go vet e typecheck del frontend
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...
	cd web && npm run typecheck

run: build ## Avvia API e worker con il login di sviluppo
	ITSM_DEV_AUTH=true ./$(BIN) all
