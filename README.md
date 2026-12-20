# English App

Инфраструктурный скелет AI English Learning Platform из [RFC-001](docs/architecture-rfc.md). Локально запускаются Go `core`, Python ARQ `ai-worker`, PostgreSQL 16, Redis 7 и Mailpit. API-ключи, аккаунты провайдеров, домен и платные подписки не нужны. Для первой загрузки публичных образов и зависимостей нужен интернет; дальше приложение работает без внешних API. Mailpit нужен только локально: в production коды входа будет отправлять Resend, эта интеграция ещё не реализована.

На хосте нужны Docker с Compose v2+ и GNU make. Go, Python, goose и линтер работают внутри контейнеров.

```sh
make bootstrap
make up
make smoke
```

`make bootstrap` создаёт `deploy/.env`, готовит права на контейнерные кэши и загружает Go-модули по `go.mod`/`go.sum`. Повторный запуск сохраняет существующий `.env`. Версии Go и инструментов закреплены в образах.

| Адрес | Назначение |
| --- | --- |
| `http://localhost:8080/api/v1/health` | Liveness процесса, не зависит от БД и Redis |
| `http://localhost:8080/api/v1/ready` | Готовность: PostgreSQL и Redis доступны; иначе 503 |
| `http://localhost:8080/v1/auth/magic-link` | Запрос кода входа; письмо смотреть в Mailpit |
| `http://localhost:8025` | Mailpit: локальный приёмник писем, в production не используется |
| `http://localhost:8080/v1/me` | Профиль текущей browser session |

Порты опубликованы только на `127.0.0.1`. PostgreSQL, Redis и SMTP Mailpit доступны только внутри сети Compose. Изменить порты можно в `deploy/.env`. Если пароль содержит спецсимволы URI, требуется URL-кодирование в `DATABASE_URL`; пример предназначен для локальных значений. Это локальный контур с локальными учётными данными, без публичного TLS и production-деплоя.

```sh
make test         # unit с race, интеграционные проверки и smoke
make lint         # целевой набор проверок Go, включая govet
make fmt          # форматирование
make deps         # обновить go.mod / go.sum после изменения импортов
make build        # образы core и ai-worker
make logs
make down         # данные сохраняются в Docker volumes
```

`make smoke` проверяет HTTP и реальную доставку JSON-задания ARQ в очередь `english:arq`, не останавливая сервисы. `make test` запускает Go unit/integration один раз с `-race`, затем smoke и Python-тесты. `make test-unit` работает без хранилищ.

Система мониторинга пока не развёрнута. `/api/v1/ready` вызывает Docker healthcheck каждые 5 секунд: он определяет статус контейнера и результат `make up --wait`. `/api/v1/health` проверяет только HTTP-процесс; сейчас его вызывает smoke, либо разработчик вручную. Эти ручки не собирают историю и не отправляют алерты. Статус unhealthy сам по себе не перезапускает контейнер: restart policy воркера действует при завершении его процесса.

Отдельная проверка `make test-resilience` временно останавливает Redis, проверяет 503 readiness и 200 health, затем восстанавливает Redis и проверяет очередь. Не запускать её одновременно с активной разработкой звонков. Остальные Docker-проекты она не затрагивает.

Миграции принадлежат `core`: Compose запускает одноразовый goose-контейнер до обоих приложений. При ошибке миграции приложения не стартуют. Начальная миграция фиксирует базовую версию, не создавая доменные таблицы раньше реализации их контрактов.

```sh
make migration-create NAME=add_users
make migrate
make migrate-status
```

В `core/deployments/local.yaml` — настройки таймаутов и адресов; секреты подключения — в окружении. Неизвестные YAML-поля и неполный конфиг отвергаются до запуска. Поддерживается только `mode: local`; платные интеграции ещё не реализованы и не включаются добавлением ключа. Локальная cookie `session` ставится без `Secure`, потому что контур работает по HTTP.

`AUTH_CODE_SECRET` можно задать в `deploy/.env`. Если значение пустое, `core` генерирует эфемерный секрет при старте: после перезапуска ранее выданные коды входа перестают действовать.

`POST /v1/auth/magic-link`:

| Сценарий | HTTP |
| --- | --- |
| Письмо отправлено | 202 |
| Превышен лимит пяти писем в час | 202, письмо не отправляется |
| Некорректный email | 400 |
| Ошибка SMTP или БД | 500 |

Существование аккаунта на ответ не влияет. При ошибке SMTP код уже записан и учитывается в лимите; повторный запрос выдаёт новый код, пока лимит не исчерпан.

Структура:

```text
core/cmd/                  точка входа
core/config/               загрузка и валидация настроек
core/internal/app/         app.New, HTTP, health и жизненный цикл
core/internal/entities/    доменные данные
core/internal/use_cases/   прикладные действия
core/internal/repositories/ хранение
core/internal/handlers/    HTTP
core/internal/adapters/    внешние адаптеры: SMTP и публикация ARQ
core/internal/test/        интеграционные проверки
core/migrations/           goose SQL
ai/worker/                 ARQ lifecycle и инфраструктурное smoke-задание
web/                       место будущего React-клиента
```

Новые области Go размещаются в `internal/entities/<domain>`, `internal/use_cases/<domain>`, `internal/repositories/<domain>`; HTTP handlers — в `internal/handlers/http`. Пустые пакеты заранее не создаются. Go публикует задания ARQ в JSON, очередь `english:arq`. Релей outbox и продуктовый `process_call` ещё не реализованы; smoke по-прежнему ставит инфраструктурное `check_infrastructure`.

Результаты анализа спецификаций, границы скелета и порядок дальнейшей работы — в [плане основы сервиса](docs/service-skeleton.md). Правила архитектуры, Go и работы агентов — в [AGENTS.md](AGENTS.md).
