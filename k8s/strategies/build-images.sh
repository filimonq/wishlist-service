#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
baseline=$(mktemp -d)
trap 'rm -rf -- "$baseline"' EXIT
git archive 038caccdcce5e402858f5b503c05dbe7325d79c5 | tar -x -C "$baseline"

build() {
    local version=$1 source=$2
    local image="filimonq/wishlist-service:strategies-$version"
    docker build -f "$PWD/Dockerfile" --build-arg "APP_VERSION=$version" -t "$image" "$source"
    local expected_id
    expected_id=$(docker image inspect --format '{{.Id}}' "$image")
    docker image save "$image" | (
        local docker_env
        docker_env=$(minikube -p "${MINIKUBE_PROFILE:-sre}" docker-env --shell bash)
        eval "$docker_env"
        docker image load
        if [[ $(docker image inspect --format '{{.Id}}' "$image") != "$expected_id" ]]; then
            echo "ID образа $image в minikube отличается от локальной сборки" >&2
            exit 1
        fi
    )
}

build v1 "$baseline"
build v2 .
