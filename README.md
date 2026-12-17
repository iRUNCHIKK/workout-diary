<<<<<<< HEAD
# Дневник тренировок (workout + stats)

| Сервис  | HTTP | gRPC | Роль |
|---------|------|------|------|
| **workout** | 8082 | — | тренировки, outbox → Kafka |
| **stats**   | 8083 | **9083** | Kafka consumer, статистика, рекорды |

Однопользовательский режим (`user_id = 1`). Авторизация не нужна. ID — целые числа.

## Быстрый старт

```bash
cd workout-diary
docker compose down -v
docker compose up -d --build
# или: make rebuild
```

## API

### workout (HTTP) — http://localhost:8082/swagger/

- `GET/POST /api/v1/exercises`
- `GET/POST /api/v1/workouts`
- `POST /api/v1/workouts/{id}/exercises`
- `POST /api/v1/workouts/{id}/exercises/{weId}/sets`
- `POST /api/v1/workouts/{id}/complete` → Kafka
- `DELETE /api/v1/workouts/{id}`

### stats HTTP — http://localhost:8083/swagger/

- `GET /api/v1/stats/overview`
- `GET /api/v1/stats/records`
- `GET /api/v1/stats/history`
- `GET /api/v1/stats/exercises/{id}/progress`

### stats gRPC — localhost:9083

Сервис `stats.v1.StatsService` (reflection включён):

| RPC | Описание |
|-----|----------|
| `GetOverview` | обзор |
| `GetRecords` | личные рекорды |
| `GetHistory` | история тренировок |
| `GetProgress` | прогресс по `exercise_id` |

Proto: `stats/api/proto/stats.proto`

```bash
# нужен grpcurl
grpcurl -plaintext localhost:9083 list
grpcurl -plaintext localhost:9083 list stats.v1.StatsService
grpcurl -plaintext localhost:9083 stats.v1.StatsService/GetOverview
grpcurl -plaintext localhost:9083 stats.v1.StatsService/GetRecords
grpcurl -plaintext localhost:9083 stats.v1.StatsService/GetHistory
grpcurl -plaintext -d '{"exercise_id":"2"}' localhost:9083 stats.v1.StatsService/GetProgress
```

## Сценарий проверки

```bash
# 1–5: создать и завершить тренировку через workout HTTP (см. swagger :8082)
# 6: через 2–5 сек
curl -s http://localhost:8083/api/v1/stats/overview
grpcurl -plaintext localhost:9083 stats.v1.StatsService/GetOverview
```

Логи pipeline:

```bash
docker compose logs workout --tail 30   # published event ...
docker compose logs stats --tail 30     # processed workout.completed ...
```

Kafka UI: http://localhost:8090

## Архитектура

```
Client → workout:8082 (HTTP)
              ↓ complete (PG + outbox)
         Kafka topic workout.events
              ↓
         stats consumer → stats-db + Redis
Client → stats:8083 (HTTP)  и  stats:9083 (gRPC)
```

## Windows PowerShell

```powershell
curl.exe -s http://localhost:8083/api/v1/stats/overview
Invoke-RestMethod http://localhost:8083/api/v1/stats/overview
```

## Остановка

```bash
docker compose down -v
```

## Синхронное взаимодействие микросервисов через gRPC

Помимо асинхронного обмена событиями через Kafka, сервисы поддерживают синхронный запрос-ответ:

- `Workout Service` выступает gRPC-клиентом;
- `Stats Service` предоставляет `StatsService.GetOverview` на порту `9083`;
- агрегирующий REST endpoint `GET http://localhost:8082/api/v1/dashboard/overview` вызывает `StatsService.GetOverview` и возвращает полученную статистику;
- адрес gRPC-сервиса задаётся переменной `STATS_GRPC_ADDR` (в Docker Compose — `stats:9083`).

Так можно отдельно продемонстрировать оба вида межсервисного взаимодействия: синхронный gRPC и асинхронный Kafka.

## Unit-тесты и покрытие

Запуск Unit-тестов обоих Go-модулей:

```bash
make test
```

Формирование отдельных отчётов покрытия:

```bash
make coverage
```

Команда создаёт `workout/coverage.out` и `stats/coverage.out`, считает покрытие каждого сервиса отдельно и проверяет порог не менее 50%.

Новый gRPC endpoint можно проверить после запуска системы:

```bash
curl http://localhost:8082/api/v1/dashboard/overview
```

Для прямой проверки gRPC API Stats Service:

```bash
grpcurl -plaintext localhost:9083 stats.v1.StatsService/GetOverview
```

## Unit-тесты и покрытие

Из корневой папки проекта:

```bash
make test
make coverage
```

`make coverage` формирует `coverage.out` отдельно для `workout` и `stats`, затем проверяет, что покрытие каждого сервиса не ниже 50%. Проверка реализована небольшим Go-инструментом `tools/coverage/main.go`, поэтому не зависит от `awk` и работает в Windows PowerShell, CMD и Unix-подобных оболочках.

Для просмотра подробного отчёта по функциям:

```bash
cd workout
go tool cover -func=coverage.out
cd ../stats
go tool cover -func=coverage.out
```


### Проверка покрытия тестами

Команда `make coverage` запускает тесты и рассчитывает покрытие отдельно для `workout` и `stats`, даже если один из сервисов не достигает порога. Сгенерированные protobuf-файлы (`*.pb.go`) исключаются из расчёта, поскольку это автоматически созданный код, а не прикладная логика. Для тестирования запросов PostgreSQL в `workout` используется `pgxmock`; реальная база для unit-тестов не требуется.
=======
# workout-diary
>>>>>>> e39648bef372744499614a8aac5f6a7c4baf0609
