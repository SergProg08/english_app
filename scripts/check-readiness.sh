#!/bin/sh
# Always restore Redis, even when a check fails or the command is interrupted.
set -eu
compose() {
    docker compose --env-file "${COMPOSE_ENV_FILE:?run via make test-resilience}" "$@"
}
restore() { compose start redis >/dev/null; }
trap restore EXIT
trap 'exit 1' INT TERM
compose stop redis >/dev/null
compose exec -T core sh -ec '
    test "$(curl -s -o /dev/null -w "%{http_code}" http://localhost:8080/api/v1/ready)" = 503
    curl --fail --silent http://localhost:8080/api/v1/health
'
restore
# Retry boundedly while Redis reopens its listener.
for attempt in 1 2 3 4 5; do
    if compose exec -T core curl --fail --silent http://localhost:8080/api/v1/ready; then
        exit 0
    fi
    sleep 1
done
exit 1
