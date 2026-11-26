.DEFAULT_GOAL := help

.PHONY: help test vet race bench build run run-hello-world run-chat-room run-auth test-examples

##@ Development

help: ## List available targets
	@awk 'BEGIN { FS = ":.*##"; printf "\n\033[1mUsage:\033[0m make <target>\n" } \
		/^##@/ { printf "\n\033[1;33m%s\033[0m\n", substr($$0, 5) } \
		/^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[1;32m%-18s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

test: ## Run all tests
	go test ./...

vet: ## Run go vet
	go vet ./...

race: ## Run tests with the race detector
	go test -race ./...

bench: ## Run benchmarks
	go test -run '^$$' -bench . -benchmem ./...

build: ## Build every package
	go build ./...

test-examples: ## Vet, test, and build the example modules
	go test ./examples/hello-world
	cd examples/auth && go vet ./... && go test -race ./... && go build -o /dev/null .
	cd examples/chat-room && go vet ./... && go test -race ./... && go build ./...

##@ Examples

run: ## Run the hello counter on :8080
	go run ./examples/hello

run-hello-world: ## Run the hello-world example on :8080
	go run ./examples/hello-world

run-chat-room: ## Run the chat-room example on :8080
	cd examples/chat-room && go run .

run-auth: ## Run the auth example on :8080
	cd examples/auth && go run .
