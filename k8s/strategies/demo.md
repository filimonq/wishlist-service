## rolling

```bash
cd "$(git rev-parse --show-toplevel)/k8s/strategies"
k() { kubectl --context=sre -n wishlist "$@"; }
k get deploy wishlist-demo-blue wishlist-demo-green
k apply -f routes/blue.yaml
k set env deploy/wishlist-demo-blue APP_VERSION=v1
k rollout status deploy/wishlist-demo-blue
./traffic.sh 3

INTERVAL=0.4 ./traffic.sh 90 & traffic_pid=$!
sleep 2
k set env deploy/wishlist-demo-blue APP_VERSION=v2
k rollout status deploy/wishlist-demo-blue
wait "$traffic_pid"
./traffic.sh 3

k set env deploy/wishlist-demo-blue APP_VERSION=v1
k rollout status deploy/wishlist-demo-blue
```

## blue/green

```bash
./traffic.sh 3
k apply -f routes/green.yaml
sleep 2
./traffic.sh 3
k apply -f routes/blue.yaml
sleep 2
./traffic.sh 3
```

## canary

```bash
set -o pipefail
for split in 90-10 50-50 0-100; do
  echo "$split"
  k apply -f "routes/canary-$split.yaml" || break
  sleep 2
  ./traffic.sh 100 | grep -E '^v[12]:' || break
done
```

## a/b

```bash
k apply -f routes/ab.yaml
sleep 2
./traffic.sh 3
./traffic.sh 3 beta
```

## shadow

```bash
k apply -f routes/shadow.yaml
sleep 2
reply=$(./traffic.sh 1)
printf '%s\n' "$reply"
id=$(printf '%s\n' "$reply" | sed -n 's/.*request_id=//p')
sleep 1
test -n "$id" && k logs -l app=wishlist-demo --prefix --since=2m --tail=-1 | grep -F "$id"
k apply -f routes/blue.yaml
```
