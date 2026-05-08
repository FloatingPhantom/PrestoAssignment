CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS charging_stations (
    charger_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    latitude NUMERIC(9,6),
    longitude NUMERIC(9,6),
    time_zone TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT charging_stations_latitude_range CHECK (latitude IS NULL OR latitude BETWEEN -90 AND 90),
    CONSTRAINT charging_stations_longitude_range CHECK (longitude IS NULL OR longitude BETWEEN -180 AND 180)
);

CREATE TABLE IF NOT EXISTS tou_schedules (
    schedule_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    charger_id TEXT NOT NULL REFERENCES charging_stations(charger_id) ON DELETE CASCADE,
    effective_date DATE NOT NULL,
    expires_date DATE,
    currency CHAR(3) NOT NULL DEFAULT 'USD',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tou_schedules_valid_dates CHECK (expires_date IS NULL OR expires_date > effective_date)
);

CREATE INDEX IF NOT EXISTS tou_schedules_charger_date_idx
    ON tou_schedules (charger_id, effective_date DESC, expires_date);

CREATE TABLE IF NOT EXISTS tou_periods (
    period_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES tou_schedules(schedule_id) ON DELETE CASCADE,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    price_per_kwh NUMERIC(10,4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tou_periods_positive_price CHECK (price_per_kwh > 0),
    CONSTRAINT tou_periods_unique_start UNIQUE (schedule_id, start_time)
);

CREATE INDEX IF NOT EXISTS tou_periods_schedule_start_idx
    ON tou_periods (schedule_id, start_time);