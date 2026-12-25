# TripGo — trip-service

Сервис поездок такси на Go: создать поездку, получить её и завершить.
Контракт [HTTP API](contracts/openapi/trip-service.openapi.yaml) и схема PostgreSQL
сохранены с первой работы. Во [второй работе](https://github.com/course-go-autumn-2026/course/tree/main/homework/tasks/02-architecture-and-observability)
добавлены разделение на слои, тесты, структурированные логи, трассировка и метрики.

[Архитектура](#архитектура) · [Проверки](#проверки) · [Наблюдаемость](#наблюдаемость) · [Мутационные тесты](docs/mutations.md)

## Требования

- Go 1.26+ (проверено на Go 1.27.1), Make, `awk`, компилятор C для `-race`.
- [`tripgoctl`](https://github.com/course-go-autumn-2026/course-infra) и Docker для локального окружения с PostgreSQL и Observability.
- [`goose`](https://github.com/pressly/goose) в `PATH` — миграции:
  `go install github.com/pressly/goose/v3/cmd/goose@latest`
- `curl`, по желанию `psql` для проверок
- `golangci-lint` v2 (проверено на 2.15.0) для `make lint`.

## Запуск

```bash
tripgoctl cluster start        # один раз на машине
tripgoctl environment start    # lab 2 из environment.toml, создаёт .env
tripgoctl connect              # адреса PostgreSQL, Collector, Jaeger, Prometheus и Grafana
make migrate                   # накатить миграции
make run                       # запустить сервис на HTTP_ADDR (по умолчанию :8080)
```

Команды выполняются из корня проекта в Linux/WSL. `Makefile` подхватывает
`.env` сам. После запуска во втором терминале проверьте `curl -i localhost:8080/ready`.

## Проверки

| Цель | Что делает |
|---|---|
| `make run` | запустить сервис |
| `make migrate` | накатить миграции |
| `make migrate-down` | откатить последнюю миграцию |
| `make generate` | обновить сервер OpenAPI и моки `mockgen` из `//go:generate` |
| `go build ./...` | собрать все пакеты |
| `make test` | запустить unit-тесты дважды с `-race`, записать `bin/coverage.out`, проверить порог 50% для domain + usecase |
| `make test-integration` | дважды выполнить тесты репозиториев с `-race -tags=integration` на реальном PostgreSQL |
| `make lint` | проверить форматирование, ошибки и границы слоёв через `depguard` |

Unit-тестам не нужны PostgreSQL и Collector. Хендлеры проверяются через `httptest`,
зависимости сценариев — через `gomock`. Версии генераторов закреплены в `go.mod`.
После `make generate` проверьте `git diff -- internal/generated internal/usecase internal/http`.

Для интеграционных тестов нужны локальная БД из `.env` и `make migrate`.
Тесты создают свои UUID и удаляют данные через `t.Cleanup`. В `TestTransaction_Rollback`
после двух успешных вставок функция возвращает ошибку, а тест проверяет, что
вне транзакции не видны ни поездка, ни запись истории.

Покрытие `domain` и `usecase` — **93,2% (69 из 74 операторов)**. Строка `total`
у `go tool cover` включает также транспорт и сгенерированный код. Отдельно
проведено [мутационное тестирование: 25/28 → 28/28](docs/mutations.md).

## Docker

[`deploy/Dockerfile`](deploy/Dockerfile) собирает сервис в две стадии:

- **сборка** на `golang:1.27-alpine`: статический бинарь (`CGO_ENABLED=0`,
  `-trimpath -ldflags="-s -w"`). Зависимости скачиваются отдельным слоем, поэтому
  правка кода не сбрасывает их кеш;
- **итоговый образ** на `gcr.io/distroless/static-debian13:nonroot`: внутри только
  бинарь, без исходников, тулчейна, кеша сборки и шелла. Процесс запускается от
  пользователя `nonroot`.

[`.dockerignore`](.dockerignore) не пускает в контекст сборки `.git`, `.env`,
`.tripgo/`, `bin/`, тесты и файлы редактора.

Сборка выполняется из корня репозитория:

```bash
docker build -f deploy/Dockerfile -t trip-service:lab02 .
```

Запуск рядом с PostgreSQL из `tripgoctl`. Бд доступна на `localhost` хоста,
поэтому контейнеру нужна сеть хоста. Конфигурация передаётся при запуске, в
образ `.env` не попадает:

```bash
docker run --rm --network host --env-file .env trip-service:lab02
```

Проверка: `curl localhost:8080/ready` → `200`. `docker stop` отправляет
`SIGTERM`, и сервис завершается штатно, через graceful shutdown.

## Переменные окружения

Обязательные параметры проверяются на старте: при ошибке сервис не запускается и
пишет причину в лог. Шаблон — [`.env.example`](.env.example).

| Переменная | По умолчанию | Описание |
|---|---|---|
| `HTTP_ADDR` | — (обязательная) | адрес HTTP-сервера, например `:8080` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `SHUTDOWN_TIMEOUT` | `10s` | сколько ждать завершения активных запросов при остановке |
| `HTTP_READ_HEADER_TIMEOUT` | `2s` | таймаут чтения заголовков запроса |
| `HTTP_READ_TIMEOUT` | `5s` | таймаут чтения всего запроса |
| `HTTP_WRITE_TIMEOUT` | `10s` | таймаут записи ответа |
| `HTTP_IDLE_TIMEOUT` | `30s` | сколько держать keep-alive соединение без запросов |
| `DATABASE_URL` | — (обязательная) | строка подключения к PostgreSQL |
| `DATABASE_MAX_CONNS` | `10` | максимум соединений в пуле |
| `DATABASE_MIN_CONNS` | `2` | минимум соединений в пуле |
| `DATABASE_MAX_CONN_LIFETIME` | `30m` | время жизни соединения |
| `DATABASE_CONNECT_TIMEOUT` | `5s` | таймаут проверки бд (`Ping`) на старте |
| `DATABASE_QUERY_TIMEOUT` | `3s` | таймаут одного запроса к бд |

Настройки OpenTelemetry для окружения lab 2 (примеры из `.env`, порты уточняйте через `tripgoctl connect`):

| Переменная | Пример | Назначение |
|---|---|---|
| `OTEL_SERVICE_NAME` | `trip-service` | имя сервиса |
| `OTEL_RESOURCE_ATTRIBUTES` | `service.namespace=tripgo,deployment.environment=local` | атрибуты ресурса |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://localhost:22318` | базовый адрес Collector для трейсов и метрик |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | используемые экспортёры поддерживают OTLP по HTTP |
| `OTEL_TRACES_SAMPLER` | `parentbased_always_on` | учитывать решение родительского спана, записывать корневые |
| `OTEL_METRIC_EXPORT_INTERVAL` | `60000` | интервал экспорта метрик в миллисекундах |

## API

Источник — [`contracts/openapi/trip-service.openapi.yaml`](contracts/openapi/trip-service.openapi.yaml).

| Метод | Путь | Ответы |
|---|---|---|
| `POST` | `/api/v1/trips` | `201` + `Location`, `400`, `409 driver_busy`, `500` |
| `GET` | `/api/v1/trips/{tripId}` | `200`, `400`, `404 trip_not_found`, `500` |
| `POST` | `/api/v1/trips/{tripId}/finish` | `200`, `400`, `404 trip_not_found`, `409 trip_completed`, `500` |
| `GET` | `/health` | `200`, пока процесс жив; в бд не ходит |
| `GET` | `/ready` | `200`, если бд доступна, иначе `503` |

Пример:

```bash
curl -i -X POST localhost:8080/api/v1/trips -H 'content-type: application/json' \
  -d '{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
       "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
       "start_point":{"latitude":59.9398,"longitude":30.3146},
       "end_point":{"latitude":59.9290,"longitude":30.3626},
       "price":1450}'
```

## Архитектура

Путь запроса на создание поездки:

```text
POST /api/v1/trips
  → chi → HTTP-хендлер → create.Usecase → trip.New
                            │
                            └─ TxManager.Do
                               ├─ trips.Save  → INSERT trips
                               ├─ history.Add → INSERT trip_status_history
                               └─ COMMIT → счётчик tripgo.trips.created
```

Это порядок вызовов. Зависимости в коде направлены к домену: сценарий знает
интерфейсы хранилища и транзакций, а конкретные реализации получает в конструкторе.

```
cmd/trip-service/           точка входа: конфиг, логгер, сигналы
internal/container/         сборка зависимостей, запуск и остановка сервера
internal/config/            конфигурация из env
internal/domain/trip/       инварианты поездки, переходы статусов и ошибки
internal/model/             запись истории статусов
internal/usecase/trip/      сценарии create, get и finish, границы транзакций
internal/http/              транспорт, middleware, преобразование DTO и ошибок
internal/repository/trip/   SQL-запросы к поездкам и истории через pgx + squirrel
internal/infra/postgres/    пул, транзакции, инструментирование pgx
internal/infra/telemetry/   ресурс OTel, провайдеры, экспортёры и бизнес-метрики
internal/infra/logging/     обработчик slog с контекстом спана
internal/generated/         код из OpenAPI (не редактируется руками)
migrations/                 миграции goose
deploy/                     Dockerfile
contracts/                  копия контрактов курса (не редактируется)
```

Интерфейсы объявлены у потребителя. Например, [сценарию создания](internal/usecase/trip/create/contract.go)
от репозитория поездок нужен только `Save`, а [сценарию завершения](internal/usecase/trip/finish/contract.go)
нужны `GetByID` и `Finish`. Хендлеры аналогично объявляют узкие интерфейсы
сценариев. Поэтому тесты подменяют только нужные методы, а смена транспорта
не требует изменения домена. `depguard` запрещает импорт HTTP, драйвера БД
и сгенерированных типов API из домена и сценариев.

## Наблюдаемость

`Recover → Tracing → Logging → Metrics → обработчик`. `chi` определяет шаблон
до входа в `Metrics`. В метрики попадает `/api/v1/trips/{tripId}`, а не UUID:
число временных рядов не растёт вместе с количеством поездок.

### От лога до запроса в PostgreSQL

1. Выполните `POST` из раздела [API](#api). При `LOG_LEVEL=info` в stdout
   появятся JSON-записи `trip created` и `request handled` с общим `trace_id`.
2. Откройте Jaeger из `tripgoctl connect` и вставьте `trace_id` в поиск.
   При локальном порте `22686` прямая ссылка — `http://localhost:22686/trace/<trace_id>`.
3. Раскройте `INSERT` и проверьте `db.operation.name`, `db.collection.name`.
   Две таблицы записываются между `BEGIN` и `COMMIT`. Вложенный `INSERT`
   с `pgx.prepare_stmt.name` — подготовка выражения, а не повторная запись.

![Jaeger: POST /api/v1/trips, транзакция и атрибуты операции INSERT](docs/images/jaeger.png)

`otelhttp` извлекает W3C `traceparent` и создаёт серверный спан. Контекст проходит
через сценарий в `pgx`. `TraceHandler` добавляет идентификаторы текущего спана в
записи `slog` с контекстом. Тела HTTP-запросов и ответов в лог не записываются.
На запрос приходится одна итоговая запись: `INFO` для `2xx` и `4xx`, `ERROR` для `5xx`.
При панике до отправки заголовков клиент получает `500 internal_error`, стек остаётся в логе.

### Метрики и Grafana

В Grafana выберите **Dashboards → New → Import**, загрузите [JSON дашборда](docs/grafana.json).
Он рассчитан на источник Prometheus с UID `prometheus` и `exported_job="tripgo/trip-service"`.
Для графиков `rate` и `increase` нужны как минимум две точки: повторите запросы
после первого экспорта и дождитесь следующего сбора.

![Grafana: 25 созданных и 20 завершённых поездок, RPS, коды ответа и P95](docs/images/grafana.png)

| Инструмент OTel | Что показывает |
|---|---|
| `http.server.request.duration` | гистограмма времени ответа по методу, шаблону и статусу |
| `http.server.active_requests` | сколько HTTP-запросов сейчас в работе, по методу и шаблону |
| `db.client.operation.duration` | время SQL-операций по операции, таблице и `error.type` при ошибке |
| `tripgo.trips.created` | созданные поездки после успешного коммита |
| `tripgo.trips.completed` | завершённые поездки после успешного коммита |

На скриншоте `0` активных HTTP-запросов означает, что в момент измерения запросы
не обрабатывались. Бизнес-счётчики относятся к текущему процессу, а не ко всей БД.
Повторите `POST` с тем же водителем до завершения поездки: ожидаются `409 driver_busy`,
`ROLLBACK` в Jaeger и одна неуспешная операция в Prometheus:

```promql
db_client_operation_duration_seconds_count{
  db_operation_name="INSERT", db_collection_name="trips",
  pgx_operation_type="query", error_type="23505"
}
```

### Проверка отказа Collector и остановки

В отдельном терминале запустите второй экземпляр с заведомо недоступным
OTLP-адресом. БД должна быть доступна:

```bash
make run HTTP_ADDR=127.0.0.1:8081 OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:1 OTEL_METRIC_EXPORT_INTERVAL=1000
```

После сообщения об ошибке экспорта выполните `curl -i localhost:8081/ready`:
ожидается `200`. При `SIGINT` или `SIGTERM` сервис прекращает принимать запросы,
ждёт обработки текущих, закрывает пул и завершает OTel. На экспорт остаётся
не более двух секунд в пределах общего `SHUTDOWN_TIMEOUT`. Сбой экспорта даёт
`WARN`, ошибки остановки HTTP или пула возвращаются вызывающему коду.

## Решения

### Менеджер транзакций

Реализация — [`internal/infra/postgres/transaction/tx.go`](internal/infra/postgres/transaction/tx.go).
Интерфейс `Do(ctx, fn func(ctx) error) error` объявлен в пакетах `create` и `finish`
слоя usecase. Хендлеры не знают ни про `pgx`, ни про пул.

- `Do` открывает транзакцию, кладёт её в `context` под неэкспортируемым ключом
  и вызывает `fn` с новым контекстом.
- `fn` вернула `nil` → `COMMIT`. Вернула ошибку → `ROLLBACK`, и наружу уходит
  исходная ошибка: `errors.Is` в хендлере по-прежнему её распознаёт. Если упал
  и сам откат, обе ошибки склеиваются через `errors.Join`.
- Паника внутри `fn` → `ROLLBACK`, паника летит дальше.
- Откат выполняется с `context.WithoutCancel`: он доходит до бд, даже если
  клиент уже оборвал запрос.
- Вложенный `Do` находит транзакцию в контексте и переиспользует её. Commit или
  rollback делает только внешний `Do`.
- Репозитории берут исполнителя через `TxManager.Executor`: есть транзакция в
  контексте — работают через неё, нет — через пул. Транзакция не передаётся
  аргументом методов. Вызов репозитория вне `Do` выполняется в автокоммите.

### Уровень изоляции: Read Committed

Это уровень PostgreSQL по умолчанию. От гонок здесь защищают не уровень
изоляции, а ограничения и условия в запросах (см. ниже), поэтому повышать его не
нужно. `Serializable` тоже закрыл бы гонки, но при конфликте возвращает ошибку
`40001`, и тогда нужен цикл повторов, а это лишняя сложность для MVP.

### Запрет двух активных поездок у водителя

Частичный уникальный индекс в миграции:

```sql
CREATE UNIQUE INDEX trips_driver_active_unique_idx ON trips (driver_id) WHERE status = 'active';
```

Проверка `SELECT` перед `INSERT` не работает: два параллельных запроса оба
увидят, что водитель свободен. Индекс делает проверку и запись одной операцией
в бд. Второй параллельный `INSERT` ждёт на индексе и после коммита первого
получает `23505`. Репозиторий распознаёт `23505` **именно на этом индексе**
(по `ConstraintName`) и возвращает `domain.ErrDriverBusy`, то есть `409
driver_busy`. Коллизия первичного ключа даст `500`, а не «водитель занят».
Индекс частичный, поэтому завершённые поездки не мешают водителю взять новую.

Транзакция в создании нужна для атомарности двух вставок (`trips` и
`trip_status_history`), а не для защиты от гонки.

Проверено: 20 параллельных запросов на одного водителя дают ровно один `201`.

### Защита от двойного завершения

Условие на статус стоит прямо в `UPDATE`:

```sql
UPDATE trips SET status = 'completed', finished_at = $1, updated_at = $1
WHERE id = $2 AND status = 'active'
```

Проверка и запись — одна команда. Второй параллельный `UPDATE` ждёт блокировку
строки, после коммита первого перепроверяет `WHERE`, видит `completed` и
обновляет 0 строк. В этом случае репозиторий возвращает `ErrTripCompleted`
(`409`). Отсутствие поездки (`404`) проверяется на этапе `GetByID` до обновления. `finished_at` не
перезаписывается.

Проверено: 20 параллельных `finish` одной поездки дают один `200` и
девятнадцать `409`, в журнале одна запись `active → completed`.

### Ошибки

Доменные ошибки превращаются в HTTP-ответы в одном месте —
[`domainerror.Problem`](internal/http/domainerror/domainerror.go).
Поля `type`, `title`, `status`, `code` заданы для каждой ошибки и
совпадают с контрактом. Для `500` настоящая ошибка пишется в лог, а клиенту
уходит общий текст. Ошибки разбора параметров пути и заголовков (кривой
`tripId`) перехватывает `ParamErrorHandler`, поэтому они тоже отдаются в
problem+json, без внутренних имён Go-типов.

### Время

`started_at`, `finished_at` и `changed_at` в журнале выставляет сервис, один
раз на операцию, поэтому поездка и запись в журнале получают одно и то же
время. Наружу время всегда отдаётся в UTC.

## Ограничения

- Таблица в `otelpgx` определяется по простым `FROM`, `INTO`, `UPDATE` из текущих
  репозиториев. Для новых схем, JOIN и CTE правила потребуется пересмотреть.
- Отсутствующее в теле поле координат неотличимо от `0`: без `start_point`
  поездка начнётся в точке `(0, 0)`. Отсутствующие `user_id` и `driver_id`
  ловятся (это нулевой UUID).
