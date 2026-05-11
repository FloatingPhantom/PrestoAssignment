# Database Schema

Relational schema for the EV Charger TOU Pricing service. PostgreSQL 16. The single migration lives at [migrations/0001_init.sql](migrations/0001_init.sql).

---

## 1. Entity-Relationship Diagram

```mermaid
erDiagram
    CHARGING_STATIONS ||--o{ TOU_SCHEDULES : "has versions"
    TOU_SCHEDULES    ||--o{ TOU_PERIODS    : "contains windows"

    CHARGING_STATIONS {
        TEXT          charger_id PK "public ID used in URLs"
        TEXT          name              "display name"
        NUMERIC_9_6   latitude          "nullable, -90..90"
        NUMERIC_9_6   longitude         "nullable, -180..180"
        TEXT          time_zone         "IANA zone, e.g. America/New_York"
        TIMESTAMPTZ   created_at
        TIMESTAMPTZ   updated_at
    }

    TOU_SCHEDULES {
        UUID          schedule_id PK "gen_random_uuid()"
        TEXT          charger_id  FK "-> charging_stations"
        DATE          effective_date "first local date schedule applies"
        DATE          expires_date   "exclusive end, nullable"
        CHAR_3        currency       "ISO-4217, default USD"
        TIMESTAMPTZ   created_at
        TIMESTAMPTZ   updated_at
    }

    TOU_PERIODS {
        UUID          period_id   PK "gen_random_uuid()"
        UUID          schedule_id FK "-> tou_schedules"
        TIME          start_time     "local, inclusive"
        TIME          end_time       "local, exclusive"
        NUMERIC_10_4  price_per_kwh  "positive"
        TIMESTAMPTZ   created_at
    }
```

> Type names like `NUMERIC_9_6` are written with underscores because Mermaid does not allow parentheses in column types. The actual SQL types are `NUMERIC(9,6)`, `NUMERIC(10,4)`, and `CHAR(3)`.

---

## 2. Cardinality and Lifecycle

| From → To | Cardinality | On parent delete |
|---|---|---|
| `charging_stations` → `tou_schedules` | 1 : N | `CASCADE` (charger deletion removes its schedules) |
| `tou_schedules` → `tou_periods` | 1 : N | `CASCADE` (schedule deletion removes its periods) |

Each charger may have **zero or many** schedule versions; lookups always pick the *latest applicable* one. A schedule has at least one period (enforced in the service layer), and the periods together must cover the full local day from `00:00` to `00:00`.

---

## 3. Tables in Detail

### 3.1 `charging_stations`

| Column | Type | Constraints | Notes |
|---|---|---|---|
| `charger_id` | `TEXT` | `PRIMARY KEY` | Operator-meaningful public ID used in API paths. |
| `name` | `TEXT` | `NOT NULL` | Display name. |
| `latitude` | `NUMERIC(9,6)` | nullable, `-90 .. 90` | `CHECK` constraint `charging_stations_latitude_range`. |
| `longitude` | `NUMERIC(9,6)` | nullable, `-180 .. 180` | `CHECK` constraint `charging_stations_longitude_range`. |
| `time_zone` | `TEXT` | `NOT NULL` | IANA zone name; validated in Go via `time.LoadLocation`. |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT now()` | |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT now()` | Currently not auto-updated by trigger. |

### 3.2 `tou_schedules`

| Column | Type | Constraints | Notes |
|---|---|---|---|
| `schedule_id` | `UUID` | `PRIMARY KEY DEFAULT gen_random_uuid()` | Requires `pgcrypto` extension. |
| `charger_id` | `TEXT` | `NOT NULL REFERENCES charging_stations(charger_id) ON DELETE CASCADE` | Pricing is charger-specific. |
| `effective_date` | `DATE` | `NOT NULL` | First local date the schedule may apply. |
| `expires_date` | `DATE` | nullable | **Exclusive** end date. `NULL` means open-ended. |
| `currency` | `CHAR(3)` | `NOT NULL DEFAULT 'USD'` | ISO-4217. |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT now()` | Used as tiebreaker in lookup. |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT now()` | |

Constraints:
- `tou_schedules_valid_dates`: `expires_date IS NULL OR expires_date > effective_date`.

Indexes:
- `tou_schedules_charger_date_idx` on `(charger_id, effective_date DESC, expires_date)` — supports the latest-applicable lookup.

### 3.3 `tou_periods`

| Column | Type | Constraints | Notes |
|---|---|---|---|
| `period_id` | `UUID` | `PRIMARY KEY DEFAULT gen_random_uuid()` | |
| `schedule_id` | `UUID` | `NOT NULL REFERENCES tou_schedules(schedule_id) ON DELETE CASCADE` | |
| `start_time` | `TIME` | `NOT NULL` | Local wall-clock, **inclusive**. |
| `end_time` | `TIME` | `NOT NULL` | Local wall-clock, **exclusive**; `00:00` means end of day. |
| `price_per_kwh` | `NUMERIC(10,4)` | `> 0` | Decimal rate. |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT now()` | |

Constraints:
- `tou_periods_positive_price`: `price_per_kwh > 0`.
- `tou_periods_unique_start`: `UNIQUE (schedule_id, start_time)` — prevents two periods starting at the same minute in one schedule.

Indexes:
- `tou_periods_schedule_start_idx` on `(schedule_id, start_time)` — supports ordered period reads.

---

## 4. Key Read Path

The schedule-for-a-date lookup is the single most important query in the service.

```sql
SELECT s.schedule_id, s.charger_id, s.effective_date,
       s.expires_date, s.currency, c.time_zone
FROM tou_schedules s
JOIN charging_stations c ON c.charger_id = s.charger_id
WHERE s.charger_id = $1
  AND s.effective_date <= $2::date
  AND (s.expires_date IS NULL OR s.expires_date > $2::date)
ORDER BY s.effective_date DESC, s.created_at DESC
LIMIT 1;
```

Followed by:

```sql
SELECT to_char(start_time, 'HH24:MI'),
       to_char(end_time,   'HH24:MI'),
       price_per_kwh::text
FROM tou_periods
WHERE schedule_id = $1
ORDER BY start_time;
```

---

## 5. Write Paths

### 5.1 Replace schedule for a single charger

Inside one transaction:
1. Verify charger exists.
2. `INSERT` a row into `tou_schedules` (creates a new version).
3. `INSERT` each period into `tou_periods`.
4. Commit.

### 5.2 Bulk replace across many chargers

Same as above, but step 1–3 are repeated for each charger inside a single transaction. The whole bulk is **all-or-nothing**.

---

## 6. Design Decisions Encoded in the Schema

| Decision | Encoded by |
|---|---|
| Pricing is per charger, not per region | `tou_schedules.charger_id` foreign key |
| Schedules are versioned by date, history preserved | `effective_date` + nullable `expires_date` |
| Exclusive end semantics | `expires_date > date` and `end_time` exclusive |
| Decimal-exact prices | `NUMERIC(10,4)`, never `FLOAT` |
| Time-of-use is a local concept | `time_zone` on the charger, `TIME` (no zone) on periods |
| Cleanup is automatic | `ON DELETE CASCADE` on both child tables |
| IDs are non-sequential | UUIDs from `gen_random_uuid()` |

---