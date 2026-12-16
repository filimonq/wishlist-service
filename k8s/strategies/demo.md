## rolling

```bash
cd "$(git rev-parse --show-toplevel)/k8s/strategies"
k() { kubectl --context="${KUBE_CONTEXT:-sre}" -n wishlist "$@"; }
k get deploy wishlist-demo-blue wishlist-demo-green
./route.sh blue
k set image deploy/wishlist-demo-blue wishlist-service=filimonq/wishlist-service:strategies-v1
k rollout status deploy/wishlist-demo-blue
./traffic.sh 3

INTERVAL=0.4 ./traffic.sh 90 & traffic_pid=$!
k set image deploy/wishlist-demo-blue wishlist-service=filimonq/wishlist-service:strategies-v2
k rollout status deploy/wishlist-demo-blue
wait "$traffic_pid"
./traffic.sh 3

k set image deploy/wishlist-demo-blue wishlist-service=filimonq/wishlist-service:strategies-v1
k rollout status deploy/wishlist-demo-blue
```

## blue/green

```bash
./traffic.sh 3
./route.sh green
./traffic.sh 3
./route.sh blue
./traffic.sh 3
```

## canary

```bash
set -o pipefail
for split in 90-10 50-50 0-100; do
  echo "$split"
  ./route.sh "canary-$split" || break
  ./traffic.sh 100 | grep -E '^v[12]:' || break
done
```

## a/b

```bash
./route.sh ab
./traffic.sh 3
./traffic.sh 3 beta
```

## shadow

```bash
./route.sh shadow
./shadow-check.sh
./route.sh blue
```
