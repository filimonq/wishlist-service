#!/usr/bin/env bash
set -euo pipefail

count=${1:-1}
group=${2:-}
if [[ ! $count =~ ^[1-9][0-9]*$ || $# -gt 2 ]]; then
    echo "Использование: $0 COUNT [beta]" >&2
    exit 2
fi

url=${DEMO_URL:-http://127.0.0.1:8888/}
headers=()
if [[ -n $group ]]; then
    headers=(-H "x-user-group: $group")
fi

declare -A totals=()
for ((i=1; i<=count; i++)); do
    response=$(curl -sS --max-time 5 -D - -o /dev/null "${headers[@]}" "$url")
    row=$(awk '
        { sub(/\r$/, "") }
        /^HTTP\// {status = $2}
        tolower($1) == "x-app-version:" {version = $2}
        tolower($1) == "x-pod-name:" {pod = $2}
        tolower($1) == "x-request-id:" {id = $2}
        END {print status, version, pod, id}
    ' <<< "$response")
    read -r status version pod id <<< "$row"
    printf '%s status=%s version=%s pod=%s group=%s request_id=%s\n' "$(date +%T)" "$status" "$version" "$pod" "${group:-default}" "$id"
    if [[ $status != 200 || -z $version || -z $pod || -z $id ]]; then
        echo "Нет успешного ответа Wishlist через Gateway" >&2
        exit 1
    fi
    case $version in
        v1|v2) ;;
        *) echo "Неизвестная версия Wishlist: $version" >&2; exit 1 ;;
    esac
    totals["$version"]=$(( ${totals["$version"]:-0} + 1 ))
    if [[ ${INTERVAL:-0} != 0 && $i -lt $count ]]; then sleep "$INTERVAL"; fi
done
for version in "${!totals[@]}"; do
    printf '%s: %d/%d\n' "$version" "${totals[$version]}" "$count"
done
