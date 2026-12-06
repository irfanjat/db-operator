IMG ?= ghcr.io/irfanjat/db-operator:latest
KIND_CLUSTER ?= db-operator

.PHONY: all
all: build

.PHONY: build
build: ## Build the operator binary (requires Go locally)
	go build -o bin/manager main.go

.PHONY: docker-build
docker-build: ## Build the Docker image
	docker build -t $(IMG) .

.PHONY: docker-push
docker-push: ## Push the Docker image
	docker push $(IMG)

.PHONY: kind-load
kind-load: docker-build ## Build and load image into kind cluster
	kind load docker-image $(IMG) --name $(KIND_CLUSTER)

.PHONY: install
install: ## Install CRDs into cluster
	kubectl apply -f config/crd/

.PHONY: deploy
deploy: install ## Deploy operator to cluster
	kubectl create namespace db-operator-system --dry-run=client -o yaml | kubectl apply -f -
	kubectl apply -f config/rbac/
	kubectl apply -f config/manager/

.PHONY: helm-install
helm-install: ## Install via Helm
	helm upgrade --install db-operator helm/db-operator

.PHONY: helm-uninstall
helm-uninstall: ## Uninstall via Helm
	helm uninstall db-operator

.PHONY: sample
sample: ## Apply sample CR
	kubectl apply -f config/samples/

.PHONY: test
test: ## Run unit tests
	go test ./... -v -cover

.PHONY: lint
lint: ## Run linter
	golangci-lint run ./...

.PHONY: manifests
manifests: ## Generate CRD manifests (requires controller-gen)
	controller-gen rbac:roleName=manager-role crd webhook paths="./..." output:crd:artifacts:config=config/crd

.PHONY: kind-create
kind-create: ## Create kind cluster
	kind create cluster --name $(KIND_CLUSTER)

.PHONY: kind-delete
kind-delete: ## Delete kind cluster
	kind delete cluster --name $(KIND_CLUSTER)

.PHONY: kind-deploy
kind-deploy: kind-create ## Full deploy to kind
	$(MAKE) kind-load
	$(MAKE) deploy

.PHONY: clean
clean: ## Clean build artifacts
	rm -rf bin/

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
