# Обновление Wishlist через Envoy Gateway

Стенд запускает две версии Wishlist в namespace `wishlist`. У каждой свой Deployment на две реплики и свой Service. Обе используют одну базу PostgreSQL и один Docker-образ. Версию задаёт `APP_VERSION`. В HTTP-ответе заголовки `X-App-Version` и `X-Pod-Name` показывают, какая версия и какой Pod обработали запрос.

## Установка

Нужны Docker, minikube, kubectl и Helm. Команды выполняются из корня репозитория. Для нового кластера сначала пройдите шаги 1–4 базовой инструкции: они создают профиль `sre`, настройки приложения, Secret, PostgreSQL и схему БД. [Запуск Wishlist в minikube](../README.md)

Соберите образ и загрузите его в работающий профиль:

```bash
eval "$(minikube -p sre docker-env -u)"
docker build -t filimonq/wishlist-service:strategies-v1 .
minikube -p sre image load --daemon=true filimonq/wishlist-service:strategies-v1
```

Установите Envoy Gateway и разверните приложение. Начальный маршрут направляет все запросы в blue (`v1`). Версия green (`v2`) готова принимать трафик через свой Service.

```bash
helm upgrade --install eg oci://docker.io/envoyproxy/gateway-helm \
  --version v1.9.4 --kube-context sre -n envoy-gateway-system \
  --create-namespace --wait --timeout 5m

kubectl --context=sre apply -k k8s/strategies/blue
kubectl --context=sre apply -k k8s/strategies/green
kubectl --context=sre apply -f k8s/strategies/gateway.yaml -f k8s/strategies/routes/blue.yaml
kubectl --context=sre -n wishlist rollout status deployment/wishlist-demo-blue
kubectl --context=sre -n wishlist rollout status deployment/wishlist-demo-green
kubectl --context=sre -n wishlist wait --for=condition=Programmed gateway/wishlist-demo --timeout=180s
```

Если образ пересобран под тем же тегом, после загрузки обновите Pod командой `kubectl --context=sre -n wishlist rollout restart deployment/wishlist-demo-blue deployment/wishlist-demo-green`.

Для доступа с компьютера пробросьте порт Service, созданного Envoy для этого Gateway. Пока команда работает, приложение доступно по адресу [localhost:8888](http://localhost:8888/).

```bash
selector='gateway.envoyproxy.io/owning-gateway-namespace=wishlist,gateway.envoyproxy.io/owning-gateway-name=wishlist-demo'
proxy=$(kubectl --context=sre -n envoy-gateway-system get svc -l "$selector" -o name)
kubectl --context=sre -n envoy-gateway-system port-forward "$proxy" 8888:80
```

## Стратегии обновления

Откройте второй терминал в корне репозитория. Скрипт `traffic.sh` отправляет указанное число GET-запросов через Gateway и подсчитывает ответы каждой версии. Файлы в `routes/` описывают разные правила одного HTTPRoute. Применяйте их по одному. Обновление маршрута занимает несколько секунд.

```bash
cd k8s/strategies
k() { kubectl --context=sre -n wishlist "$@"; }
./traffic.sh 1
```

### Rolling

Deployment blue заменяет Pod по очереди. Настройки `maxSurge: 1` и `maxUnavailable: 0` позволяют запустить дополнительный Pod и дождаться его готовности перед остановкой старого. Во время обновления в ответах видна смена версий.

```bash
k apply -f routes/blue.yaml
INTERVAL=0.4 ./traffic.sh 90 & traffic_pid=$!
sleep 2
k set env deployment/wishlist-demo-blue APP_VERSION=v2
k rollout status deployment/wishlist-demo-blue
wait "$traffic_pid"

k set env deployment/wishlist-demo-blue APP_VERSION=v1
k rollout status deployment/wishlist-demo-blue
```

### Blue/Green

HTTPRoute переключает весь трафик на готовый Service green. Для отката достаточно вернуть маршрут на blue.

```bash
for target in blue green blue; do
  k apply -f "routes/$target.yaml"
  sleep 2
  ./traffic.sh 5
done
```

### Canary

Веса маршрута задают долю запросов для каждой версии. В небольшой выборке фактические доли могут отличаться от заданных.

```bash
for split in 90-10 50-50 0-100; do
  k apply -f "routes/canary-$split.yaml"
  sleep 2
  ./traffic.sh 100
done
```

### A/B

Запрос с заголовком `x-user-group: beta` получает ответ green. Остальные запросы обрабатывает blue. Второй аргумент скрипта задаёт значение заголовка.

```bash
k apply -f routes/ab.yaml
sleep 2
./traffic.sh 5
./traffic.sh 5 beta
```

### Shadow

Blue отвечает клиенту, а Envoy отправляет копию запроса в green. Зеркалирование включено для главной страницы и публичного чтения вишлиста. Запросы на изменение данных обрабатывает только blue.

```bash
k apply -f routes/shadow.yaml
sleep 2
request_id=$(./traffic.sh 1 | sed -n 's/.*request_id=//p')
k logs -l app=wishlist-demo --prefix --since=2m --tail=-1 | grep -F "$request_id"
```

В логах обеих версий появится один и тот же `request_id`. Чтобы вернуть исходный маршрут, выполните `k apply -f routes/blue.yaml`. [Логи проверок всех пяти стратегий](logs/)
