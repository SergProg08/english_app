.DEFAULT_GOAL := help
# The test targets share one local stack; serialize them even with make -j.
.NOTPARALLEL:
COMPOSE_ENV_FILE := deploy/$(if $(wildcard deploy/.env),.env,.env.example)
export COMPOSE_ENV_FILE
export LOCAL_UID := $(shell id -u)
export LOCAL_GID := $(shell id -g)
export MIGRATION_NAME = $(NAME)
COMPOSE = docker compose --env-file $(COMPOSE_ENV_FILE)
TOOLS = $(COMPOSE) run --rm --no-deps tools

.PHONY: help bootstrap up down stop logs ps build prepare deps fmt lint lint-fix test test-unit test-go-unit test-python test-integration smoke test-resilience migrate migrate-status migration-create shell

help: ## Список команд
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "%-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

bootstrap: ## Подготовить локальный env, кэши и зависимости
	@test -f deploy/.env || cp deploy/.env.example deploy/.env
	@chmod 600 deploy/.env
	$(COMPOSE) build tools
	$(MAKE) prepare
	$(MAKE) deps

up: ## Собрать и поднять локальный контур, дождаться готовности
	$(COMPOSE) up --build --wait --wait-timeout 180 core ai-worker mailpit

stop: ## Остановить контейнеры, сохранив статус и данные
	$(COMPOSE) stop

down: ## Остановить контур, сохранив данные
	$(COMPOSE) down

logs: ## Читать логи приложения
	$(COMPOSE) logs --follow core ai-worker

ps: ## Состояние контейнеров
	$(COMPOSE) ps -a

build: ## Собрать образы приложения
	$(COMPOSE) build core ai-worker

prepare: ## Подготовить права только на контейнерные кэши
	$(COMPOSE) run --rm --no-deps --user 0:0 tools sh -ec 'for path in /go/pkg/mod /cache/build; do if [ "$$(stat -c %u:%g "$$path")" != "$$LOCAL_UID:$$LOCAL_GID" ]; then chown -R "$$LOCAL_UID:$$LOCAL_GID" "$$path"; fi; done'
	$(COMPOSE) run --rm --no-deps --user 0:0 linter sh -ec 'if [ "$$(stat -c %u:%g /cache/lint)" != "$(LOCAL_UID):$(LOCAL_GID)" ]; then chown -R $(LOCAL_UID):$(LOCAL_GID) /cache/lint; fi'

deps: ## Обновить go.mod/go.sum и загрузить зависимости
	$(TOOLS) sh -ec 'go mod tidy && go mod download'

fmt: ## Отформатировать Go-код
	$(TOOLS) gofmt -w cmd config internal

lint: ## Проверить Go-код и тесты с integration-тегом
	$(COMPOSE) run --rm --no-deps linter golangci-lint run --build-tags=integration

lint-fix: ## Применить автоисправления линтера
	$(COMPOSE) run --rm --no-deps linter golangci-lint run --fix --build-tags=integration

test: test-integration test-python ## Все тесты; Go запускается один раз с race

test-unit: test-go-unit test-python ## Unit-тесты без запуска хранилищ

test-go-unit:
	$(TOOLS) go test -race -count=1 ./...

test-python:
	$(COMPOSE) run --build --rm --no-deps ai-worker python -m unittest discover -s tests -v

test-integration: up ## Go unit/integration с race и smoke локального контура
	$(TOOLS) go test -race -count=1 -tags=integration ./...
	$(MAKE) smoke

smoke: ## Проверить HTTP и доставку ARQ, не останавливая сервисы
	$(COMPOSE) exec -T core curl --fail --silent http://localhost:8080/api/v1/health
	$(COMPOSE) exec -T core curl --fail --silent http://localhost:8080/api/v1/ready
	$(COMPOSE) run --rm --no-deps ai-worker python -m worker.smoke

test-resilience: up ## Проверить отказ/восстановление Redis (временно останавливает Redis)
	sh scripts/check-readiness.sh
	$(MAKE) smoke

migrate: ## Применить миграции (только core владеет схемой)
	$(COMPOSE) up -d --wait postgres
	$(TOOLS) sh -ec 'goose -dir migrations postgres "$$DATABASE_URL" up'

migrate-status: ## Показать версии миграций
	$(COMPOSE) up -d --wait postgres
	$(TOOLS) sh -ec 'goose -dir migrations postgres "$$DATABASE_URL" status'

migration-create: ## Создать SQL-миграцию: make migration-create NAME=add_users
	$(COMPOSE) run --rm --no-deps -e MIGRATION_NAME tools sh -ec 'case "$$MIGRATION_NAME" in ""|[!a-z]*|*[!a-z0-9_]*) echo "NAME must match [a-z][a-z0-9_]*" >&2; exit 1;; esac; goose -dir migrations create "$$MIGRATION_NAME" sql'

shell: ## Shell с Go-инструментами
	$(TOOLS) bash
