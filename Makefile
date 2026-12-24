SHELL := /bin/bash
COMPOSE := docker compose
SHOP := http://127.0.0.1:$(or $(SHOP_PORT),18000)
GRAFANA := http://127.0.0.1:$(or $(GRAFANA_PORT),13000)
FAULT ?= random

.DEFAULT_GOAL := help
.PHONY: help up break fault fix test unit lint memory logs down

help: ## Show this list
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  %-8s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

up: ## Build and start the lab, and wait until it is ready
	$(COMPOSE) build
	$(COMPOSE) up --detach --wait --wait-timeout 180
	@echo "Grafana: $(GRAFANA)"

break: ## Break the shop at random, or with FAULT=expired-cert, slow-query or chatty-shop
	@curl -fsS -X PUT $(SHOP)/fault/$(FAULT)

fault: ## Show what is broken: the answer to the exercise
	@curl -fsS $(SHOP)/fault

fix: ## Switch the fault off
	@curl -fsS -X DELETE $(SHOP)/fault

test: ## Check the running lab: all three signals, their links, the dashboards and the alert
	@SHOP=$(SHOP) GRAFANA=$(GRAFANA) python3 test/e2e.py

unit: ## Test the demo app (needs Go)
	cd app && go test -race ./...

lint: ## Check the configs with the tools' own validators, and test the alert
	$(COMPOSE) config --quiet
	$(COMPOSE) build --quiet otel-collector prometheus loki tempo
	docker run --rm observability-lab-otel-collector validate --config /etc/otelcol-contrib/config.yaml
	docker run --rm --entrypoint promtool observability-lab-prometheus check config --lint-fatal /etc/prometheus/prometheus.yml
	docker run --rm --entrypoint promtool observability-lab-prometheus test rules /etc/prometheus/rules_test.yml
	docker run --rm observability-lab-loki -config.file=/etc/loki/loki.yaml -verify-config
	docker run --rm observability-lab-tempo -config.file=/etc/tempo.yaml -config.verify=true

memory: ## Show the memory use of each container
	@$(COMPOSE) stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}'

logs: ## Follow the logs of all containers
	$(COMPOSE) logs --follow

down: ## Stop the lab and delete its data
	$(COMPOSE) down --volumes --remove-orphans
