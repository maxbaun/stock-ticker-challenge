APP ?= stock-ticker-challenge-api
IMAGE_VERSION ?= latest

.PHONY: build dev deploy test

build:
	docker build -f build/package/$(APP)/Dockerfile -t $(APP):$(IMAGE_VERSION) .

dev: build
	docker run --rm --name $(APP) --env-file .env \
		-p 5000:5000 -p 5001:5001 -p 5002:5002 \
		$(APP):$(IMAGE_VERSION)

deploy: build
	minikube image load $(APP):$(IMAGE_VERSION)
	minikube addons enable ingress
	kubectl -n ingress-nginx wait --for=condition=ready pod -l app.kubernetes.io/component=controller --timeout=180s
	kubectl apply -f deployments/kubernetes/$(APP)
	kubectl rollout restart deployment/$(APP)
	kubectl rollout status deployment/$(APP)

test:
	go vet ./...
	go test -race ./...
