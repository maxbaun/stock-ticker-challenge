APP ?= stock-ticker-challenge-api
IMAGE_VERSION ?= latest

.PHONY: build dev deploy test

build:
	docker build -f build/package/$(APP)/Dockerfile -t $(APP):$(IMAGE_VERSION) .

dev:
	docker compose up --build

deploy: build
	minikube image load $(APP):$(IMAGE_VERSION)
	minikube addons enable ingress
	kubectl apply $(addprefix -f ,$(filter-out %/secret.yaml,$(wildcard deployments/kubernetes/$(APP)/*.yaml)))
	@kubectl get secret $(APP)-secrets >/dev/null 2>&1 || kubectl apply -f deployments/kubernetes/$(APP)/secret.yaml
	@if [ -n "$$ALPHA_VANTAGE_API_KEY" ]; then \
		kubectl create secret generic $(APP)-secrets \
			--from-literal=ALPHA_VANTAGE_API_KEY="$$ALPHA_VANTAGE_API_KEY" \
			--dry-run=client -o yaml | kubectl apply -f -; \
	fi
	kubectl rollout restart deployment/$(APP)
	kubectl rollout status deployment/$(APP)

test:
	go vet ./...
	go test -race ./...
