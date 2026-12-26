# Run `make help` for the list.

# Ports on your machine. Override with e.g. `make up MAILPIT_PORT=8026`.
API_PORT ?= 8088
MAILPIT_PORT ?= 8025
export API_PORT MAILPIT_PORT

TEST_DATABASE_URL ?= postgres://ledgerly:ledgerly_dev@localhost:5433/ledgerly?sslmode=disable

.PHONY: help up down reset logs seed install mobile test test-api test-mobile lint security generate

help: ## Show this help
	@grep -E "^[a-z-]+:.*## " $(MAKEFILE_LIST) | sed "s/:.*## /	/"

up: ## Start Postgres, the API and Mailpit
	docker compose up -d --build --wait
	@echo "API:     http://localhost:$(API_PORT)/v1/health"
	@echo "Mailpit: http://localhost:$(MAILPIT_PORT)"

down: ## Stop everything (data is kept)
	docker compose down

reset: ## Stop everything and delete the database volume
	docker compose down --volumes

logs: ## Follow the API logs
	docker compose logs -f api

seed: ## Load fake demo data (run after `make up`)
	docker compose exec -T api /seed

install: ## Install mobile dependencies
	cd mobile && npm ci

mobile: ## Start Expo for Expo Go
	cd mobile && npx expo start

test: test-api test-mobile ## Run every test

test-api: export TEST_DATABASE_URL := $(TEST_DATABASE_URL)
test-api: ## Go unit and integration tests
	docker compose up -d --wait db
	cd api && go test -count=1 ./...

test-mobile: ## Jest tests
	cd mobile && npm test

lint: ## Formatters, linters and type check
	cd api && test -z "$$(gofmt -l .)" && go vet ./... && golangci-lint run ./...
	cd mobile && npm run typecheck && npm run lint

security: ## The same scanners CI runs
	cd api && go run github.com/securego/gosec/v2/cmd/gosec@v2.31.0 -exclude-generated ./...
	cd api && go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
	cd mobile && npm audit --audit-level=high
	cd mobile && npx expo export --platform android --no-bytecode && node scripts/check-secrets.mjs --require-bundle
	docker run --rm -v "$(CURDIR):/repo" zricethezav/gitleaks:v8.30.1 git /repo --redact
	docker run --rm -v "$(CURDIR):/src" semgrep/semgrep:1.189.0 semgrep scan --config p/default --error --metrics=off /src
	docker build -t ledgerly-api:scan ./api
	docker run --rm -v /var/run/docker.sock:/var/run/docker.sock aquasec/trivy:0.77.0 image --severity HIGH,CRITICAL --exit-code 1 ledgerly-api:scan

generate: ## Regenerate the sqlc code
	docker run --rm -v "$(CURDIR)/api:/src" -w /src sqlc/sqlc:1.32.0 generate
