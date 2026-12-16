#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
case ${1:-} in
    blue|green|ab|shadow|canary-90-10|canary-50-50|canary-0-100) route=$1 ;;
    *) echo "Использование: $0 blue|green|ab|shadow|canary-90-10|canary-50-50|canary-0-100" >&2; exit 2 ;;
esac
k=(kubectl --context="${KUBE_CONTEXT:-sre}" -n wishlist --request-timeout=5s)
generation=$("${k[@]}" apply -f "routes/$route.yaml" -o jsonpath='{.metadata.generation}')
url=${DEMO_URL:-http://127.0.0.1:8888/}
deadline=$((SECONDS + 60))

while ((SECONDS < deadline)); do
    if "${k[@]}" get httproute wishlist-demo -o json | jq -e --argjson gen "$generation" '
        .metadata.generation == $gen and any(.status.parents[]?;
            .controllerName == "gateway.envoyproxy.io/gatewayclass-controller"
            and .parentRef.name == "wishlist-demo" and .parentRef.sectionName == "http"
            and ([.conditions[] | select(.observedGeneration == $gen and .status == "True") | .type]
                 | contains(["Accepted", "ResolvedRefs"])))' >/dev/null; then
        if headers=$(curl -fsS --max-time 2 -D - -o /dev/null "$url") &&
            awk -v expected="$route" 'tolower($1) == "x-demo-route:" {sub(/\r$/, "", $2); if ($2 == expected) ok=1} END {exit !ok}' <<< "$headers"; then
            echo "Envoy применил маршрут $route (generation $generation)"
            exit 0
        fi
    fi
    sleep 1
done
echo "Маршрут $route (generation $generation) не подтверждён через $url за 60 секунд" >&2
"${k[@]}" get httproute wishlist-demo -o jsonpath='{.status.parents[*].conditions}' >&2
exit 1
