# Go IoT Analytics

Сервис потоковой аналитики CPU и RPS от IoT-устройств. Принимает события по HTTP, вычисляет скользящее среднее по 50 предыдущим измерениям, определяет аномалии по Z-score и сохраняет историю и результаты в Redis. Развёртывается в Minikube с HPA и NGINX Ingress. Мониторинг: Prometheus, Grafana, Alertmanager.

## Требования

Go 1.26+, Docker, Minikube, Helm, Python 3 и Locust для нагрузки. Стенд проверялся на macOS ARM64. Команды выполняются из корня проекта.

## Локальный запуск

```bash
docker run -d --name iot-redis -p 127.0.0.1:6379:6379 \
  redis:7-alpine --maxmemory 128mb --maxmemory-policy volatile-lru \
  --save '' --appendonly no

go mod download
go test -race ./...
go run ./tests/synthetic
go run .
```

Сервис доступен на `http://localhost:8080`. Если контейнер `iot-redis` уже существует, используйте `docker start iot-redis` вместо повторного `docker run`.

```bash
curl -fsS http://localhost:8080/health
curl -fsS http://localhost:8080/ready
curl -fsS -X POST http://localhost:8080/ingest \
  -H 'Content-Type: application/json' \
  -d '{"device_id":"device-01","cpu":45,"rps":600}'
curl -fsS 'http://localhost:8080/analyze?device_id=device-01'
curl -fsS 'http://localhost:8080/analyze?device_id=device-01&cache=false'
curl -fsS http://localhost:8080/metrics
```

Первые 50 событий для устройства заполняют окно; до этого `ready=false`. Поле `timestamp` необязательно. `/debug/pprof/` доступен непосредственно у приложения, но не через Ingress.

### Переменные окружения

| Переменная | Значение по умолчанию |
|---|---|
| PORT | 8080 |
| REDIS_ADDR | localhost:6379 |
| REDIS_PASSWORD | пусто (локальный Redis без auth) |
| WORKERS | 4 |
| QUEUE_SIZE | 4096 |
| CACHE_TTL | 300 секунд |

## Развёртывание в Kubernetes

Для свежего кластера. В существующем кластере не пересоздавайте Secret без необходимости.

```bash
docker build -t go-iot-analytics:1.0.0 .
minikube start --driver=docker --container-runtime=containerd --cpus=4 --memory=5120
minikube addons enable metrics-server
minikube addons enable ingress
minikube image load go-iot-analytics:1.0.0
minikube kubectl -- apply -f k8s/namespace.yaml

# Выполняется один раз для нового namespace:
REDIS_PASSWORD=$(openssl rand -hex 24)
minikube kubectl -- -n iot-analytics create secret generic iot-redis-secret \
  --from-literal=redis-password="$REDIS_PASSWORD"
unset REDIS_PASSWORD

helm upgrade --install iot-redis oci://registry-1.docker.io/bitnamicharts/redis \
  --version 28.3.17 --namespace iot-analytics --kube-context minikube \
  -f k8s/redis-values.yaml --wait --timeout 5m

minikube kubectl -- apply -f k8s/configmap.yaml -f k8s/deployment.yaml \
  -f k8s/service.yaml -f k8s/hpa.yaml -f k8s/ingress.yaml
minikube kubectl -- -n iot-analytics rollout status deployment/go-iot-analytics
minikube kubectl -- -n iot-analytics get pods,svc,hpa,ingress
```

В отдельном терминале откройте доступ к Ingress:

```bash
minikube kubectl -- -n ingress-nginx port-forward svc/ingress-nginx-controller 8080:80
```

## Мониторинг

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
  --version 94.4.1 --namespace monitoring --create-namespace --kube-context minikube \
  -f monitoring/values.yaml --wait --timeout 10m
minikube kubectl -- apply -f monitoring/service-monitor.yaml \
  -f monitoring/anomaly-alert.yaml -f monitoring/grafana-dashboards.yaml
```

Откройте в отдельных терминалах три port-forward:

```bash
minikube kubectl -- -n monitoring port-forward svc/monitoring-kube-prometheus-prometheus 9090:9090
minikube kubectl -- -n monitoring port-forward svc/monitoring-grafana 3000:80
minikube kubectl -- -n monitoring port-forward svc/monitoring-kube-prometheus-alertmanager 9093:9093
```

Grafana: `http://localhost:3000`, логин `admin`. Пароль можно получить из Secret `monitoring-grafana` (не сохранять в Git). Дашборды: `/d/iot-performance`, `/d/iot-anomalies`, `/d/iot-infrastructure`. Prometheus Targets: `http://localhost:9090/targets`. Alertmanager: `http://localhost:9093`.

## Нагрузочное тестирование

```bash
python3 -m venv .venv
.venv/bin/python -m pip install locust==2.48.0
```

В отдельном терминале:

```bash
minikube kubectl -- -n iot-analytics get hpa -w
```

Основной и дополнительный тесты (новые файлы не перезаписывают сохранённые результаты):

```bash
.venv/bin/locust -f tests/locustfile.py --host http://127.0.0.1:8080 \
  --headless -u 100 -r 20 -t 5m --html /tmp/locust-main.html
.venv/bin/locust -f tests/locustfile.py --host http://127.0.0.1:8080 \
  --headless -u 400 -r 50 -t 2m --html /tmp/locust-stress.html
```

## Полученные результаты

| Показатель | Результат |
|---|---:|
| Точность прогноза на синтетических данных | 99,72% |
| Точность обнаружения аномалий / FPR | 99,43% / 0,60% |
| Локальный POST /ingest после оптимизации | 1820,50 RPS |
| Уменьшение задержки GET /analyze при чтении кэша | 33,78% |
| Docker-образ | 30,92 МБ |
| Основной тест, 5 минут | 149 000 запросов, 496,90 RPS, 14,21 мс, 0 ошибок |
| Стресс-тест, 2 минуты | 232 667 запросов, 1941,07 RPS, 28 мс, 0 ошибок |
| HPA | 2 → 4 → 2 реплики, CPU 70% |

Логи и отчёты находятся в `evidence/logs/`, изображения — в `evidence/screenshots/`. При завершении первого теста возникла ошибка закрытого CSV-файла Locust; итоговый CSV и терминальный вывод сохранились. Доля успешных запросов 100% относится только к двум тестам, а не к долгосрочному uptime.

## Ограничения стенда

Redis установлен без персистентности; его образ имеет тег latest. Ingress и Redis предназначены для локального учебного стенда. Для промышленной среды необходимы постоянное хранилище, фиксированные digest образов, TLS, ограничение доступа к служебным маршрутам и контроль числа уникальных устройств. Locust проверяет POST /ingest; кэш GET /analyze измерялся отдельным ApacheBench-тестом.

Остановка стенда: `minikube stop`.
