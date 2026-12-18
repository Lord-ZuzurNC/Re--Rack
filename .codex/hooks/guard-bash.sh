#!/usr/bin/env bash
set -eu
block() {
    printf 'Blocked to protect live Re::Rack: %s\n' "$1" >&2
    exit 2
}

cmd=$(jq -er '.tool_input.command | strings') || block 'cannot read Bash command'
# Inspect literal commands only. Never execute input or expand shell expressions.
cmd=${cmd//$'\\\n'/}
cmd=${cmd//\"/}
cmd=${cmd//\'/}
engine='(^|[[:space:]/(])(docker|podman)([[:space:]]|$)'
process='(^|[[:space:]/(])(kill|fuser)([[:space:]]|$)'
port='(:|(^|[[:space:]])PORT=)2463([^0-9]|$)'
compose='[[:space:]]compose[[:space:]]'
project='[[:space:]](-p|--project-name)(=|[[:space:]]+)[a-z0-9][a-z0-9_-]*([[:space:]]|$)'
envproject='(^|[[:space:]])COMPOSE_PROJECT_NAME=[a-z0-9][a-z0-9_-]*([[:space:]]|$)'
target='[[:space:]](stop|rm|kill|restart|pause|exec|cp|update|rename)([[:space:]].*)?[[:space:]]re-rack(-db)?([[:space:]:)]|$)'
while IFS= read -r part; do
    if [[ $part =~ $port && ( $part =~ $engine || $part =~ $process ) ]]; then
        block 'leave port 2463 alone'
    fi
    [[ $part =~ $engine ]] || continue
    args=" ${part#*"${BASH_REMATCH[0]}"} "
    if [[ $args =~ $compose && $args =~ [[:space:]](down|stop|rm|kill|restart)[[:space:]] ]]; then
        [[ $args =~ $project || $part =~ $envproject ]] || block 'specify a disposable Compose project with -p'
        # The live stack's Compose project is named rerack (also this folder's default name).
        [[ " ${BASH_REMATCH[0]} " =~ [=[:space:]]rerack[[:space:]] ]] && block 'rerack is the live Compose project'
        continue
    fi
    if [[ $args =~ [[:space:]]volume[[:space:]]+(prune|rm[[:space:]].*pgdata)[[:space:]] ]]; then
        block 'preserve the live pgdata volume'
    fi
    [[ $args =~ $target ]] && block 'leave re-rack and re-rack-db running and untouched'
done <<< "${cmd//[;|&]/$'\n'}"
exit 0
