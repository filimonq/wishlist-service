# Обновление Wishlist через Envoy Gateway

Стенд запускает две версии Wishlist в namespace `wishlist`. У каждой свой Deployment на две реплики и свой Service. Обе используют одну базу PostgreSQL. У каждой версии свой образ. Blue использует код коммита `038cacc`, green — текущий код. В green ответ `GET /readyz` дополнительно содержит `Cache-Control: no-store`, чтобы результат проверки готовности не кешировался. В HTTP-ответе заголовки `X-App-Version` и `X-Pod-Name` показывают, какая версия и какой Pod обработали запрос.

## Установка

Нужны Git с историей проекта, Docker, minikube, kubectl, Helm, curl и jq. Команды выполняются из корня репозитория. Для нового кластера сначала пройдите шаги 1–4 базовой инструкции: они создают профиль `sre`, настройки приложения, Secret, PostgreSQL и схему БД. [Запуск Wishlist в minikube](../README.md)

Скрипты используют контекст `sre`, а сборка загружает образы в профиль minikube `sre`. Для другого окружения задайте `KUBE_CONTEXT` и `MINIKUBE_PROFILE`. Манифесты создают ресурсы в namespace `wishlist`.

Соберите и загрузите оба образа в профиль:

```bash
eval "$(minikube -p sre docker-env -u)"
./k8s/strategies/build-images.sh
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

Откройте второй терминал в корне репозитория. Скрипт `traffic.sh` отправляет указанное число GET-запросов через Gateway и подсчитывает ответы каждой версии. Файлы в `routes/` описывают разные правила одного HTTPRoute. Применяйте их по одному. Скрипт `route.sh` ждёт подтверждения текущего поколения HTTPRoute (Accepted и ResolvedRefs), затем проверяет заголовок `X-Demo-Route` в ответе Envoy. При таймауте он завершается с ошибкой.

```bash
cd k8s/strategies
k() { kubectl --context="${KUBE_CONTEXT:-sre}" -n wishlist "$@"; }
./route.sh blue && ./traffic.sh 1
```

Например, `KUBE_CONTEXT=staging ./route.sh canary-90-10` применит маршрут в контексте `staging`. `DEMO_URL` должен вести к Envoy этого же кластера.

### Rolling

Deployment blue заменяет Pod по очереди. Настройки `maxSurge: 1` и `maxUnavailable: 0` позволяют запустить дополнительный Pod и дождаться его готовности перед остановкой старого. Во время обновления в ответах видна смена версий.

```bash
./route.sh blue
./traffic.sh 1
INTERVAL=0.4 ./traffic.sh 90 & traffic_pid=$!
k set image deployment/wishlist-demo-blue wishlist-service=filimonq/wishlist-service:strategies-v2
k rollout status deployment/wishlist-demo-blue
wait "$traffic_pid"

k set image deployment/wishlist-demo-blue wishlist-service=filimonq/wishlist-service:strategies-v1
k rollout status deployment/wishlist-demo-blue
```

### Blue/Green

HTTPRoute переключает весь трафик на готовый Service green. Для отката достаточно вернуть маршрут на blue.

```bash
for target in blue green blue; do
  ./route.sh "$target" || break
  ./traffic.sh 5
done
```

### Canary

Веса маршрута задают долю запросов для каждой версии. В небольшой выборке фактические доли могут отличаться от заданных.

```bash
for split in 90-10 50-50 0-100; do
  ./route.sh "canary-$split" || break
  ./traffic.sh 100
done
```

### A/B

Запрос с заголовком `x-user-group: beta` получает ответ green. Остальные запросы обрабатывает blue. Второй аргумент скрипта задаёт значение заголовка.

```bash
./route.sh ab
./traffic.sh 5
./traffic.sh 5 beta
```

### Shadow

Blue отвечает клиенту, а Envoy отправляет копию запроса в green. Зеркалирование включено для главной страницы и публичного чтения вишлиста. Запросы на изменение данных обрабатывает только blue.

```bash
./route.sh shadow
./shadow-check.sh
```

В логах обеих версий появится один и тот же `request_id`. Чтобы вернуть исходный маршрут, выполните `./route.sh blue`. [Логи проверок всех пяти стратегий](logs/)
