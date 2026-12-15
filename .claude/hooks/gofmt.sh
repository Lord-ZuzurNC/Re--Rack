#!/usr/bin/env bash
set -eu
path=$(jq -er '.tool_input.file_path | strings')
if [[ $path == *.go ]]; then
    gofmt -w -- "$path"
fi
