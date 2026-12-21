# GopherCRM v2: build, test and packaging targets. `make help` lists them.

BINARY      ?= bin/gophercrm
IMAGE       ?= gophercrm:local
GO          ?= go

# Servers of `make test-multidb` (scheme://user:password@host:port). The user
# must be allowed to create and drop databases named gocake_gophercrm_*.
GOCAKE_TEST_POSTGRES_URL ?= postgres://gocake:gocake@127.0.0.1:5432
GOCAKE_TEST_MYSQL_URL    ?= mysql://gocake:gocake@127.0.0.1:3306

.DEFAULT_GOAL := help
.PHONY: help build build-ui test test-multidb test-e2e lint dev docker-build clean

help: ## List the targets
	@grep -E '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-14s %s\n", $$1, $$2}'

build: ## Build the backend binary into bin/gophercrm
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/cake

build-ui: ## Install the UI's dependencies and build ui/dist
	cd ui && npm ci && npm run build

test: ## Run the backend tests on SQLite with the race detector
	$(GO) test -race -count=1 ./...

test-multidb: ## Run the backend tests on SQLite, PostgreSQL and MySQL/MariaDB
	GOCAKE_TEST_POSTGRES_URL="$(GOCAKE_TEST_POSTGRES_URL)" GOCAKE_TEST_MYSQL_URL="$(GOCAKE_TEST_MYSQL_URL)" \
		$(GO) test -race -p 1 -count=1 -v -run TestMultiDBEndToEndPortability .
	GOCAKE_TEST_POSTGRES_URL="$(GOCAKE_TEST_POSTGRES_URL)" GOPHERCRM_TEST_DIALECT=postgres \
		$(GO) test -p 1 -count=1 .
	GOCAKE_TEST_MYSQL_URL="$(GOCAKE_TEST_MYSQL_URL)" GOPHERCRM_TEST_DIALECT=mysql \
		$(GO) test -p 1 -count=1 .

test-e2e: ## Run the browser tests (builds the backend and starts it itself)
	cd ui && npm ci && npx playwright install chromium && npm run test:e2e

lint: ## gofmt, go vet and golangci-lint: all must be clean
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "gofmt needed on:"; echo "$$unformatted"; exit 1; fi
	$(GO) vet ./...
	golangci-lint run ./...

dev: ## Migrate tmp/dev.sqlite and start the API on :8765 in debug mode
	DEBUG=true $(GO) run ./cmd/cake migrations migrate
	DEBUG=true $(GO) run ./cmd/cake server

docker-build: ## Build the container image
	docker build -t $(IMAGE) .

clean: ## Remove build output
	rm -rf bin ui/dist ui/storybook-static ui/test-results ui/playwright-report
	rm -f cake gophercrm *.test *.out
