#!/usr/bin/env bash
set -u
guard="$(dirname "$0")/guard-bash.sh"
failed=0
check() {
    local output status
    output=$(jq -n --arg cmd "$2" '{tool_input:{command:$cmd}}' | "$guard" 2>&1)
    status=$?
    if [[ $status == "$1" && ( $status == 0 && -z $output || $status == 2 && $output == Blocked* ) ]]; then
        printf 'PASS %s\n' "$2"
    else
        printf 'FAIL %s (expected %s, got %s) %s\n' "$2" "$1" "$status" "$output"
        failed=1
    fi
}
check 2 'docker stop re-rack'
check 2 'podman exec -it "re-rack-db" sh'
check 2 'docker cp re-rack:/tmp/file .'
check 0 'docker logs re-rack'
check 0 'docker stop re-rack-e2e'
check 0 'docker rm re-rack-db-test'
check 2 'docker volume rm rerack_pgdata'
check 2 'docker volume prune -f'
check 0 'docker volume rm scratch'
check 2 'docker compose down -v'
check 2 'docker compose -f docker-compose.yml restart'
check 0 'docker compose -p rerack-e2e down -v'
check 2 'docker compose -p rerack down -v'
check 2 'COMPOSE_PROJECT_NAME=rerack docker compose down'
check 2 'docker compose --project-name=rerack stop'
check 0 'docker compose --project-name=tmp stop'
check 0 'COMPOSE_PROJECT_NAME=tmp docker compose rm'
check 2 'docker compose -p tmp ps && docker compose kill'
check 2 'fuser -k :2463'
check 2 'PORT=2463 docker compose up'
check 0 'docker run -p 127.0.0.1:24639:80 test'
check 0 'curl localhost:24639'
exit "$failed"
