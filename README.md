# TOU Pricing API for EV Chargers

A Go + Gin REST API backed by PostgreSQL for storing and retrieving charger-specific time-of-use pricing for EV chargers.

This README is focused on getting the application running on a new machine. For the deeper project summary, database schema, API contracts, assumptions, and design notes, see [PROJECT_REFERENCE.md](PROJECT_REFERENCE.md).

## What This App Does

- Creates EV charger records.
- Stores a complete 24-hour TOU pricing schedule for each charger.
- Retrieves the full active schedule for a charger and date.
- Retrieves the current/applicable $/kWh rate for a charger at a date and time.
- Supports all-or-nothing bulk pricing updates for multiple chargers.

## Tech Stack

- Go `1.24+`
- Gin web framework
- PostgreSQL `16`
- Docker Compose for local database setup
- Make for common local commands

## Prerequisites

Install these before running the project:

1. Go `1.24` or newer

```sh
go version
```

2. Docker Desktop or compatible Docker runtime

```sh
docker --version
docker compose version
```

3. Make

```sh
make --version
```

On macOS, `make` is usually available after installing Xcode Command Line Tools.

You do not need to install `psql` locally. The migration command runs `psql` inside the Postgres Docker container.

## Project Structure

```text
.
├── cmd/api/main.go                    # Application entrypoint
├── internal/api/handler.go            # Gin routes and HTTP handlers
├── internal/model/model.go            # Request/response models
├── internal/service/pricing.go        # TOU validation and lookup logic
├── internal/store/postgres.go         # PostgreSQL queries and transactions
├── migrations/0001_init.sql           # Database schema
├── docker-compose.yml                 # Local PostgreSQL
├── Makefile                           # Local development commands
├── openapi.yaml                       # OpenAPI contract
```

## Quick Start

From the project root:

```sh
docker compose up -d db
make migrate
make test
make run
```

The API starts on:

```text
http://localhost:8080
```

The local PostgreSQL database is exposed on host port `5433` to avoid conflicts with any local Postgres already using `5432`.

Default database URL:

```sh
postgres://tou:tou@127.0.0.1:5433/tou_pricing?sslmode=disable
```

## Local Commands

Start the database:

```sh
docker compose up -d db
```

Apply the schema migration:

```sh
make migrate
```

Run tests:

```sh
make test
```

Start the API:

```sh
make run
```

Format Go files:

```sh
make fmt
```

Stop the API:

```sh
Ctrl+C
```

Stop the database container:

```sh
docker compose down
```

Stop the database and delete local database data:

```sh
docker compose down -v
```

## Environment Variables

The Makefile provides defaults, but both values can be overridden.

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://tou:tou@127.0.0.1:5433/tou_pricing?sslmode=disable` | PostgreSQL connection string |
| `ADDR` | `:8080` | API listen address |

Example using a different API port:

```sh
ADDR=:8081 make run
```

## Verify The App Is Running

After `make run`, open another terminal and run:

```sh
curl -sS http://localhost:8080/healthz
```

Expected response:

```json
{"status":"ok"}
```

## Example Curl Flow

Run these commands after the API is running.

### 1. Create a Charger

```sh
curl -sS -X POST http://localhost:8080/v1/chargers \
  -H 'Content-Type: application/json' \
  -d '{"id":"charger-001","name":"Main Street DC Fast Charger","latitude":"40.712800","longitude":"-74.006000","timeZone":"America/New_York"}'
```

Expected response:

```json
{
  "id": "charger-001",
  "name": "Main Street DC Fast Charger",
  "latitude": "40.712800",
  "longitude": "-74.006000",
  "timeZone": "America/New_York"
}
```

If you already created this charger, PostgreSQL may reject the duplicate ID. You can either continue using the existing charger or change the ID in the curl command.

### 2. Set Sample TOU Pricing

```sh
curl -sS -X PUT http://localhost:8080/v1/chargers/charger-001/tou-pricing \
  -H 'Content-Type: application/json' \
  -d '{"effectiveDate":"2026-05-01","currency":"USD","periods":[{"startTime":"00:00","endTime":"06:00","pricePerKwh":"0.1500"},{"startTime":"06:00","endTime":"12:00","pricePerKwh":"0.2000"},{"startTime":"12:00","endTime":"14:00","pricePerKwh":"0.2500"},{"startTime":"14:00","endTime":"18:00","pricePerKwh":"0.3000"},{"startTime":"18:00","endTime":"20:00","pricePerKwh":"0.2500"},{"startTime":"20:00","endTime":"22:00","pricePerKwh":"0.2000"},{"startTime":"22:00","endTime":"00:00","pricePerKwh":"0.1500"}]}'
```

This creates a full charger-specific schedule. The service requires the periods to cover `00:00 - 00:00` without gaps or overlaps.

### 3. Retrieve the Full Schedule

```sh
curl -sS 'http://localhost:8080/v1/chargers/charger-001/tou-pricing?date=2026-05-06'
```

Expected response shape:

```json
{
  "chargerId": "charger-001",
  "effectiveDate": "2026-05-01",
  "currency": "USD",
  "timeZone": "America/New_York",
  "periods": [
    {"startTime":"00:00","endTime":"06:00","pricePerKwh":"0.1500"},
    {"startTime":"06:00","endTime":"12:00","pricePerKwh":"0.2000"},
    {"startTime":"12:00","endTime":"14:00","pricePerKwh":"0.2500"},
    {"startTime":"14:00","endTime":"18:00","pricePerKwh":"0.3000"},
    {"startTime":"18:00","endTime":"20:00","pricePerKwh":"0.2500"},
    {"startTime":"20:00","endTime":"22:00","pricePerKwh":"0.2000"},
    {"startTime":"22:00","endTime":"00:00","pricePerKwh":"0.1500"}
  ]
}
```

### 4. Retrieve the Active Rate for a Specific Date and Time

```sh
curl -sS 'http://localhost:8080/v1/chargers/charger-001/tou-pricing/current?date=2026-05-06&time=22:30'
```

Expected response:

```json
{
  "chargerId": "charger-001",
  "date": "2026-05-06",
  "time": "22:30",
  "currency": "USD",
  "timeZone": "America/New_York",
  "pricingPeriod": {
    "startTime": "22:00",
    "endTime": "00:00",
    "pricePerKwh": "0.1500"
  }
}
```

### 5. Retrieve the Current Rate Without Date/Time

```sh
curl -sS 'http://localhost:8080/v1/chargers/charger-001/tou-pricing/current'
```

When `date` or `time` is omitted, the API uses the current date/time in the charger's configured time zone.

### 6. Bulk Update Pricing for Multiple Chargers

Create a second charger first:

```sh
curl -sS -X POST http://localhost:8080/v1/chargers \
  -H 'Content-Type: application/json' \
  -d '{"id":"charger-002","name":"Second Street Charger","latitude":"40.713000","longitude":"-74.007000","timeZone":"America/New_York"}'
```

Apply the same schedule to both chargers:

```sh
curl -sS -X POST http://localhost:8080/v1/tou-pricing/bulk \
  -H 'Content-Type: application/json' \
  -d '{"chargerIds":["charger-001","charger-002"],"effectiveDate":"2026-06-01","currency":"USD","periods":[{"startTime":"00:00","endTime":"06:00","pricePerKwh":"0.1500"},{"startTime":"06:00","endTime":"12:00","pricePerKwh":"0.2000"},{"startTime":"12:00","endTime":"14:00","pricePerKwh":"0.2500"},{"startTime":"14:00","endTime":"18:00","pricePerKwh":"0.3000"},{"startTime":"18:00","endTime":"20:00","pricePerKwh":"0.2500"},{"startTime":"20:00","endTime":"22:00","pricePerKwh":"0.2000"},{"startTime":"22:00","endTime":"00:00","pricePerKwh":"0.1500"}]}'
```

Expected response:

```json
{
  "updatedChargers": ["charger-001", "charger-002"]
}
```

## Troubleshooting

### `psql: command not found`

Use `make migrate`, not direct `psql`. The Makefile runs `psql` inside the Docker container:

```sh
make migrate
```

### `pq: role "tou" does not exist`

This usually means the API connected to a different local PostgreSQL instance. This project maps Docker Postgres to host port `5433`, so make sure your `DATABASE_URL` uses:

```sh
postgres://tou:tou@127.0.0.1:5433/tou_pricing?sslmode=disable
```

### `bind: address already in use` or port `8080` is busy

Run the API on a different port:

```sh
ADDR=:8081 make run
```

Then use `http://localhost:8081` in curl commands.

### Docker database is not reachable

Check the container:

```sh
docker compose ps
docker compose logs db
```

Restart it if needed:

```sh
docker compose down
docker compose up -d db
make migrate
```

## More Documentation

- [PROJECT_REFERENCE.md](PROJECT_REFERENCE.md): design summary, schema, API contracts, assumptions.
- [PROJECT_DEEP_DIVE.md](PROJECT_DEEP_DIVE.md): detailed presenter notes and design rationale.
- [PROJECT_REVIEW_AND_FUTURE_IMPROVEMENTS.md](PROJECT_REVIEW_AND_FUTURE_IMPROVEMENTS.md): skipped items, future improvements, and production hardening ideas.
- [openapi.yaml](openapi.yaml): machine-readable OpenAPI specification.
