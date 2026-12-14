# ---- config ----
BIN_DIR := bin
CMDS    := copilot mcp-k8s
GO      := go

# ---- meta ----
.PHONY: all build test lint tidy clean $(CMDS)

all: build

# build every binary in cmd/ into ./bin
build: $(CMDS)

$(CMDS):
	$(GO) build -o $(BIN_DIR)/$@ ./cmd/$@

# run the whole test suite with race detector on
test:
	$(GO) test -race ./...

# static checks (installs nothing; uses go vet for now, swap in golangci-lint later)
lint:
	$(GO) vet ./...

# keep go.mod / go.sum honest
tidy:
	$(GO) mod tidy

clean:
	rm -rf $(BIN_DIR)

# ---- Day 5: the shop on minikube ----
# ECOM_DIR points at your ecommerce repo (cloned next to this one by default).
ECOM_DIR ?= ../ecommerce

.PHONY: cluster-up cluster-down images

# build cart + catalog images *inside* minikube's Docker, so no registry is needed
images:
	eval $$(minikube docker-env) && \
	docker build -f deploy/ecommerce/Dockerfile --build-arg SERVICE=catalog -t ecom/catalog:dev $(ECOM_DIR) && \
	docker build -f deploy/ecommerce/Dockerfile --build-arg SERVICE=cart    -t ecom/cart:dev    $(ECOM_DIR)

# one command: start minikube, build images, deploy, wait until everything is ready
cluster-up:
	minikube start --memory=4096 --cpus=2
	$(MAKE) images
	kubectl apply -f deploy/ecommerce/namespace.yaml
	kubectl apply -f deploy/ecommerce/
	kubectl -n shop wait --for=condition=Available deploy --all --timeout=180s
	kubectl -n shop get pods

cluster-down:
	kubectl delete namespace shop --ignore-not-found
