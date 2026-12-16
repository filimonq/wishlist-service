#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
reply=$(./traffic.sh 1)
echo "$reply"
[[ $reply == *"status=200 version=v1 "* ]]
id=$(sed -n 's/.*request_id=//p' <<< "$reply")
[[ -n $id ]]

for track in blue green; do
    deadline=$((SECONDS + 30))
    while true; do
        logs=$(kubectl --context="${KUBE_CONTEXT:-sre}" -n wishlist logs -l "app=wishlist-demo,track=$track" \
            --prefix --since=2m --tail=-1 --request-timeout=5s)
        if grep -F "$id" <<< "$logs"; then break; fi
        if ((SECONDS >= deadline)); then
            echo "В логах $track нет запроса $id" >&2
            exit 1
        fi
        sleep 1
    done
done
