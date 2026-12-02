# Users high-load microservice

Микросервис реализует REST API для управления пользователями и Prometheus-метрики.

## Реализованные возможности

- CRUD API через Gorilla Mux:
  - `GET /api/users`
  - `GET /api/users/{id}`
  - `POST /api/users`
  - `PUT /api/users/{id}`
  - `DELETE /api/users/{id}`
- Валидация имени и email.
- Потокобезопасное хранение пользователей в памяти с оптимизированными конкурентными чтениями.
- Асинхронный аудит успешных операций создания, обновления и удаления в stdout и S3.
- Prometheus endpoint `/metrics` со счётчиком `http_requests_total` (метки `method`, `endpoint`, `status`), гистограммой задержек и счётчиком ошибок.
- Rate limiting настраивается переменными `RATE_LIMIT` (по умолчанию `1000` запросов в секунду) и `RATE_BURST` (по умолчанию `100` запросов в пике). Обе переменные принимают положительные целые числа.
- Загрузка аватаров в Silo или другое S3-совместимое хранилище через `POST /api/users/{id}/avatar`.
- Dockerfile и запуск через Docker Compose.

## Конкурентная обработка

HTTP-запросы обрабатываются конкурентно стандартным сервером Go. Пользовательское хранилище использует атомарные снимки данных для быстрых конкурентных чтений и mutex для последовательной фиксации изменений.

После успешного создания, обновления или удаления пользователя горутина записывает операцию в stdout и, если настроен S3, сохраняет отдельный JSON-объект в бакете. HTTP-ответ не ждёт записи в S3. Ошибки записи в S3 фиксируются в журнале приложения.

Ошибки декодирования JSON, валидации и обращения к данным возвращаются клиенту в едином JSON-формате с подходящим HTTP-статусом. Ошибки операций изменения данных дополнительно записываются в журнал приложения.

## Технические требования

- Go 1.26 или новее.
- `github.com/gorilla/mux` — HTTP-маршрутизация.
- `github.com/minio/minio-go/v7` — работа с Silo и S3-совместимыми хранилищами.
- `golang.org/x/time/rate` — ограничение скорости запросов.
- `github.com/prometheus/client_golang` — сбор и публикация Prometheus-метрик.

## Запуск локально

```text
go run .
```

Записи пользователей, включая `avatar_key`, хранятся в памяти и сбрасываются при перезапуске приложения. Для записи журнала операций и загрузки аватаров в S3 задайте `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` и `S3_BUCKET`.

## Запуск через Docker Compose

```text
docker compose up --build
```

Compose запускает приложение и Silo. Журнал операций и загруженные аватары сохраняются в томе `silo_data`.

## Примеры запросов к API

После создания пользователя подставьте его `id` из ответа вместо `1` в запросах к конкретному пользователю.

```sh
curl -X POST http://localhost:8080/api/users -H 'Content-Type: application/json' -d '{"name":"Alice","email":"alice@example.com"}'
curl http://localhost:8080/api/users
curl http://localhost:8080/api/users/1
curl -X PUT http://localhost:8080/api/users/1 -H 'Content-Type: application/json' -d '{"name":"Bob","email":"bob@example.com"}'
curl -i -X DELETE http://localhost:8080/api/users/1
```