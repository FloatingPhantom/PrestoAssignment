# API Specification

Human-readable specification for the EV Charger TOU Pricing API. The machine-readable contract is [openapi.yaml](openapi.yaml).

- **Base URL (local):** `http://localhost:8080`
- **Content type:** `application/json` for all request and response bodies
- **Versioning:** All business endpoints are under `/v1/`
- **Authentication:** None in this version (see [§9 Security Notes](#9-security-notes))

---

## 1. Conventions

### 1.1 Identifiers
- `chargerId` is an operator-supplied string, unique across the system, and appears in URL paths.

### 1.2 Date and Time
- **Dates** use `YYYY-MM-DD` (ISO-8601 calendar date).
- **Times** use `HH:MM` (24-hour, zero-padded).
- All dates and times are interpreted in the **charger's local time zone** stored on the `Charger` resource.
- Pricing periods follow the rule: `startTime` is **inclusive**, `endTime` is **exclusive**. A period of `22:00–00:00` covers `22:00` through the end of the local day.

### 1.3 Money
- Prices and coordinates are transmitted as **JSON strings** to preserve decimal precision.
- `pricePerKwh` accepts a positive decimal with up to four fractional digits, e.g. `"0.1500"`. Maximum value is `999999.9999`.
- `currency` is a three-letter uppercase ISO-4217 code, e.g. `"USD"`.

### 1.4 Coordinates
- `latitude` and `longitude` are JSON strings holding decimal degrees.
- Range: `latitude ∈ [-90, 90]`, `longitude ∈ [-180, 180]`. Both fields are optional.

### 1.5 Schedule Coverage Rule
- A schedule's `periods` must cover the full local day (`00:00` through `00:00`) with **no gaps and no overlaps**. A schedule that fails this rule is rejected with `400 invalid_request`.

### 1.6 Unknown Fields
- Request decoders use `DisallowUnknownFields()`. Unknown JSON keys are rejected with `400 invalid_request`.

### 1.7 Standard Error Envelope
All non-2xx responses use:

```json
{
  "error": {
    "code": "invalid_request",
    "message": "invalid request: effectiveDate must be YYYY-MM-DD"
  }
}
```

| HTTP | `code` | When |
|---|---|---|
| `400` | `invalid_request` | Validation failure, bad JSON, unknown fields, bad parameters |
| `404` | `not_found` | Charger or schedule does not exist for the inputs |
| `500` | `internal_error` | Unexpected server-side failure |

---

## 2. Endpoints at a Glance

| Method | Path | Purpose |
|---|---|---|
| `GET`  | `/healthz` | Liveness probe |
| `POST` | `/v1/chargers` | Register a charger |
| `PUT`  | `/v1/chargers/{chargerId}/tou-pricing` | Replace a charger's TOU schedule |
| `GET`  | `/v1/chargers/{chargerId}/tou-pricing?date=YYYY-MM-DD` | Get the full active schedule for a date |
| `GET`  | `/v1/chargers/{chargerId}/tou-pricing/current[?date=&time=]` | Get the active rate at a date/time |
| `POST` | `/v1/tou-pricing/bulk` | Apply one schedule to many chargers atomically |

---

## 3. Endpoint Reference

### 3.1 Health Check

**`GET /healthz`**

Liveness probe. Always returns `200`.

Response `200 OK`:
```json
{ "status": "ok" }
```

---

### 3.2 Create Charger

**`POST /v1/chargers`**

Registers a charger so pricing can be attached to it.

Request body:
```json
{
  "id": "charger-001",
  "name": "Main Street DC Fast Charger",
  "latitude": "40.712800",
  "longitude": "-74.006000",
  "timeZone": "America/New_York"
}
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `id` | string | yes | Unique, non-empty |
| `name` | string | yes | Non-empty |
| `latitude` | string | no | Decimal degrees `-90..90` |
| `longitude` | string | no | Decimal degrees `-180..180` |
| `timeZone` | string | yes | IANA zone, validated by `time.LoadLocation` |

Response `201 Created`: echoes the created charger.

Errors:
- `400 invalid_request` — missing required fields, bad time zone, invalid coordinates
- `400 invalid_request` — duplicate `id` (mapped from PostgreSQL `unique_violation`)

---

### 3.3 Replace TOU Pricing for a Charger

**`PUT /v1/chargers/{chargerId}/tou-pricing`**

Writes a complete TOU schedule for one charger. Each call creates a new schedule version; reads pick the latest applicable one (see [§7 Versioning](#7-schedule-versioning)).

Path parameters:
- `chargerId` (string, required)

Request body:
```json
{
  "effectiveDate": "2026-05-01",
  "expiresDate": "2026-09-01",
  "currency": "USD",
  "periods": [
    { "startTime": "00:00", "endTime": "06:00", "pricePerKwh": "0.1500" },
    { "startTime": "06:00", "endTime": "12:00", "pricePerKwh": "0.2000" },
    { "startTime": "12:00", "endTime": "14:00", "pricePerKwh": "0.2500" },
    { "startTime": "14:00", "endTime": "18:00", "pricePerKwh": "0.3000" },
    { "startTime": "18:00", "endTime": "20:00", "pricePerKwh": "0.2500" },
    { "startTime": "20:00", "endTime": "22:00", "pricePerKwh": "0.2000" },
    { "startTime": "22:00", "endTime": "00:00", "pricePerKwh": "0.1500" }
  ]
}
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `effectiveDate` | string `YYYY-MM-DD` | yes | First local date the schedule applies |
| `expiresDate` | string `YYYY-MM-DD` | no | Exclusive end; must be `> effectiveDate` |
| `currency` | string | yes | Three-letter uppercase ISO code |
| `periods[]` | array | yes | Must cover the full local day, no gaps/overlaps |
| `periods[].startTime` | string `HH:MM` | yes | Inclusive |
| `periods[].endTime` | string `HH:MM` | yes | Exclusive; `00:00` means end of day |
| `periods[].pricePerKwh` | string | yes | Positive decimal, up to four fractional digits |

Response `200 OK`: returns the active schedule for `effectiveDate` after the write.
```json
{
  "chargerId": "charger-001",
  "effectiveDate": "2026-05-01",
  "expiresDate": "2026-09-01",
  "currency": "USD",
  "timeZone": "America/New_York",
  "periods": [ /* same shape as request */ ]
}
```

Errors:
- `400 invalid_request` — schema, coverage, currency, price, date, or time zone issues
- `404 not_found` — charger does not exist

---

### 3.4 Get Full TOU Schedule for a Date

**`GET /v1/chargers/{chargerId}/tou-pricing?date=YYYY-MM-DD`**

Returns the complete active schedule for the requested date.

Path parameters:
- `chargerId` (string, required)

Query parameters:
- `date` (string, required, `YYYY-MM-DD`)

Response `200 OK`:
```json
{
  "chargerId": "charger-001",
  "effectiveDate": "2026-05-01",
  "expiresDate": "2026-09-01",
  "currency": "USD",
  "timeZone": "America/New_York",
  "periods": [
    { "startTime": "00:00", "endTime": "06:00", "pricePerKwh": "0.1500" },
    { "startTime": "06:00", "endTime": "12:00", "pricePerKwh": "0.2000" },
    { "startTime": "12:00", "endTime": "14:00", "pricePerKwh": "0.2500" },
    { "startTime": "14:00", "endTime": "18:00", "pricePerKwh": "0.3000" },
    { "startTime": "18:00", "endTime": "20:00", "pricePerKwh": "0.2500" },
    { "startTime": "20:00", "endTime": "22:00", "pricePerKwh": "0.2000" },
    { "startTime": "22:00", "endTime": "00:00", "pricePerKwh": "0.1500" }
  ]
}
```

Errors:
- `400 invalid_request` — missing or malformed `date`
- `404 not_found` — no schedule applies on that date for that charger (or charger missing)

---

### 3.5 Get Current Active Rate

**`GET /v1/chargers/{chargerId}/tou-pricing/current?date=YYYY-MM-DD&time=HH:MM`**

Returns the single pricing period that contains the requested instant.

Path parameters:
- `chargerId` (string, required)

Query parameters:
- `date` (string, optional, `YYYY-MM-DD`) — defaults to **today in the charger's local time zone**
- `time` (string, optional, `HH:MM`)  — defaults to **now in the charger's local time zone**

Response `200 OK`:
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

Errors:
- `400 invalid_request` — malformed `date` or `time`, or no period covers the requested time
- `404 not_found` — charger missing or no schedule applies

---

### 3.6 Bulk Replace TOU Pricing

**`POST /v1/tou-pricing/bulk`**

Applies the same schedule to many chargers in a **single database transaction**. If any charger is missing or any insert fails, no rows are written.

Request body:
```json
{
  "chargerIds": ["charger-001", "charger-002"],
  "effectiveDate": "2026-06-01",
  "currency": "USD",
  "periods": [
    { "startTime": "00:00", "endTime": "06:00", "pricePerKwh": "0.1500" },
    { "startTime": "06:00", "endTime": "12:00", "pricePerKwh": "0.2000" },
    { "startTime": "12:00", "endTime": "14:00", "pricePerKwh": "0.2500" },
    { "startTime": "14:00", "endTime": "18:00", "pricePerKwh": "0.3000" },
    { "startTime": "18:00", "endTime": "20:00", "pricePerKwh": "0.2500" },
    { "startTime": "20:00", "endTime": "22:00", "pricePerKwh": "0.2000" },
    { "startTime": "22:00", "endTime": "00:00", "pricePerKwh": "0.1500" }
  ]
}
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `chargerIds[]` | string[] | yes | Non-empty |
| `effectiveDate` | string | yes | Same rules as single replace |
| `expiresDate` | string | no | |
| `currency` | string | yes | |
| `periods[]` | array | yes | Same coverage rules |

Response `200 OK`:
```json
{ "updatedChargers": ["charger-001", "charger-002"] }
```

Errors:
- `400 invalid_request` — empty `chargerIds`, validation failure on shared payload
- `404 not_found` — any charger ID is missing; nothing is written

---

## 4. Data Models (Response Shapes)

### `Charger`
| Field | Type | Notes |
|---|---|---|
| `id` | string | |
| `name` | string | |
| `latitude` | string | optional |
| `longitude` | string | optional |
| `timeZone` | string | IANA zone |

### `PricingPeriod`
| Field | Type | Notes |
|---|---|---|
| `startTime` | string `HH:MM` | inclusive |
| `endTime` | string `HH:MM` | exclusive; `00:00` = end of day |
| `pricePerKwh` | string | positive decimal |

### `TOUSchedule`
| Field | Type | Notes |
|---|---|---|
| `chargerId` | string | |
| `effectiveDate` | string `YYYY-MM-DD` | |
| `expiresDate` | string `YYYY-MM-DD` | optional |
| `currency` | string | ISO-4217 |
| `timeZone` | string | IANA, sourced from the charger |
| `periods` | `PricingPeriod[]` | |

### `CurrentPrice`
| Field | Type | Notes |
|---|---|---|
| `chargerId` | string | |
| `date` | string `YYYY-MM-DD` | resolved value used for lookup |
| `time` | string `HH:MM` | resolved value used for lookup |
| `currency` | string | |
| `timeZone` | string | |
| `pricingPeriod` | `PricingPeriod` | the period that matched |

### `ErrorResponse`
| Field | Type | Notes |
|---|---|---|
| `error.code` | string | `invalid_request`, `not_found`, `internal_error` |
| `error.message` | string | Human-readable description |

---

## 5. Status Code Matrix

| Endpoint | 200 | 201 | 400 | 404 | 500 |
|---|:--:|:--:|:--:|:--:|:--:|
| `GET  /healthz` | ✓ | | | | |
| `POST /v1/chargers` | | ✓ | ✓ | | ✓ |
| `PUT  /v1/chargers/{id}/tou-pricing` | ✓ | | ✓ | ✓ | ✓ |
| `GET  /v1/chargers/{id}/tou-pricing` | ✓ | | ✓ | ✓ | ✓ |
| `GET  /v1/chargers/{id}/tou-pricing/current` | ✓ | | ✓ | ✓ | ✓ |
| `POST /v1/tou-pricing/bulk` | ✓ | | ✓ | ✓ | ✓ |

---

## 6. Validation Rules (Quick Reference)

| Rule | Where enforced | Error |
|---|---|---|
| `chargerId`/`name` non-empty | service | 400 |
| `timeZone` is a valid IANA zone | service (`time.LoadLocation`) | 400 |
| `currency` matches `^[A-Z]{3}$` | service | 400 |
| `effectiveDate` parses as `YYYY-MM-DD` | service | 400 |
| `expiresDate > effectiveDate` if present | service + DB check | 400 |
| `startTime`/`endTime` match `HH:MM` (00–23 : 00–59) | service | 400 |
| `pricePerKwh` matches `^\d+(\.\d{1,4})?$` and `> 0` | service + DB check | 400 |
| Periods cover `00:00`–`00:00` with no gaps/overlaps | service | 400 |
| `chargerIds` non-empty for bulk | handler | 400 |
| Charger exists before write | store | 404 |
| Schedule exists for date | store | 404 |

---

## 10. Curl Examples

```sh
# Health
curl -sS http://localhost:8080/healthz

# Create charger
curl -sS -X POST http://localhost:8080/v1/chargers \
  -H 'Content-Type: application/json' \
  -d '{"id":"charger-001","name":"Main Street DC Fast Charger","latitude":"40.712800","longitude":"-74.006000","timeZone":"America/New_York"}'

# Replace pricing
curl -sS -X PUT http://localhost:8080/v1/chargers/charger-001/tou-pricing \
  -H 'Content-Type: application/json' \
  -d '{"effectiveDate":"2026-05-01","currency":"USD","periods":[{"startTime":"00:00","endTime":"06:00","pricePerKwh":"0.1500"},{"startTime":"06:00","endTime":"12:00","pricePerKwh":"0.2000"},{"startTime":"12:00","endTime":"14:00","pricePerKwh":"0.2500"},{"startTime":"14:00","endTime":"18:00","pricePerKwh":"0.3000"},{"startTime":"18:00","endTime":"20:00","pricePerKwh":"0.2500"},{"startTime":"20:00","endTime":"22:00","pricePerKwh":"0.2000"},{"startTime":"22:00","endTime":"00:00","pricePerKwh":"0.1500"}]}'

# Get full schedule
curl -sS 'http://localhost:8080/v1/chargers/charger-001/tou-pricing?date=2026-05-06'

# Get current rate (defaults to local now)
curl -sS 'http://localhost:8080/v1/chargers/charger-001/tou-pricing/current'

# Get current rate at a specific instant
curl -sS 'http://localhost:8080/v1/chargers/charger-001/tou-pricing/current?date=2026-05-06&time=22:30'

# Bulk replace (single full-day period; endTime "00:00" means end of the local day)
curl -sS -X POST http://localhost:8080/v1/tou-pricing/bulk \
  -H 'Content-Type: application/json' \
  -d '{"chargerIds":["charger-001","charger-002"],"effectiveDate":"2026-06-01","currency":"USD","periods":[{"startTime":"00:00","endTime":"00:00","pricePerKwh":"0.2000"}]}'
```