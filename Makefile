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
	kubectl apply -f deployments/kubernetes/$(APP)
	kubectl rollout restart deployment/$(APP)
	kubectl rollout status deployment/$(APP)

test:
	go vet ./...
	go test -race ./...
