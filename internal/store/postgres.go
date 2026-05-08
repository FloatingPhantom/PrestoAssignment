package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"github.com/presto-assignment/tou-pricing/internal/model"
	"github.com/presto-assignment/tou-pricing/internal/service"
)

type Postgres struct {
	db *sql.DB
}

func NewPostgres(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

func (p *Postgres) CreateCharger(ctx context.Context, charger model.Charger) (model.Charger, error) {
	query := `
		INSERT INTO charging_stations (charger_id, name, latitude, longitude, time_zone)
		VALUES ($1, $2, NULLIF($3, '')::numeric, NULLIF($4, '')::numeric, $5)
		RETURNING charger_id, name, COALESCE(latitude::text, ''), COALESCE(longitude::text, ''), time_zone`
	row := p.db.QueryRowContext(ctx, query, charger.ID, charger.Name, charger.Latitude, charger.Longitude, charger.TimeZone)
	if err := row.Scan(&charger.ID, &charger.Name, &charger.Latitude, &charger.Longitude, &charger.TimeZone); err != nil {
		return model.Charger{}, mapPostgresError(err)
	}
	return charger, nil
}

func (p *Postgres) GetCharger(ctx context.Context, chargerID string) (model.Charger, error) {
	query := `
		SELECT charger_id, name, COALESCE(latitude::text, ''), COALESCE(longitude::text, ''), time_zone
		FROM charging_stations
		WHERE charger_id = $1`
	var charger model.Charger
	row := p.db.QueryRowContext(ctx, query, chargerID)
	if err := row.Scan(&charger.ID, &charger.Name, &charger.Latitude, &charger.Longitude, &charger.TimeZone); err != nil {
		return model.Charger{}, mapPostgresError(err)
	}
	return charger, nil
}

func (p *Postgres) ReplaceSchedule(ctx context.Context, schedule model.TOUSchedule) (model.TOUSchedule, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return model.TOUSchedule{}, err
	}
	defer tx.Rollback()

	if err := replaceSchedule(ctx, tx, schedule); err != nil {
		return model.TOUSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.TOUSchedule{}, err
	}
	return p.GetSchedule(ctx, schedule.ChargerID, schedule.EffectiveDate)
}

func (p *Postgres) BulkReplaceSchedule(ctx context.Context, chargerIDs []string, schedule model.TOUSchedule) ([]string, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	for _, chargerID := range chargerIDs {
		current := schedule
		current.ChargerID = chargerID
		if err := replaceSchedule(ctx, tx, current); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return chargerIDs, nil
}

func (p *Postgres) GetSchedule(ctx context.Context, chargerID string, date string) (model.TOUSchedule, error) {
	query := `
		SELECT s.schedule_id::text, s.charger_id, s.effective_date::text, COALESCE(s.expires_date::text, ''), s.currency, c.time_zone
		FROM tou_schedules s
		JOIN charging_stations c ON c.charger_id = s.charger_id
		WHERE s.charger_id = $1
		  AND s.effective_date <= $2::date
		  AND (s.expires_date IS NULL OR s.expires_date > $2::date)
		ORDER BY s.effective_date DESC, s.created_at DESC
		LIMIT 1`

	var scheduleID string
	var schedule model.TOUSchedule
	row := p.db.QueryRowContext(ctx, query, chargerID, date)
	if err := row.Scan(&scheduleID, &schedule.ChargerID, &schedule.EffectiveDate, &schedule.ExpiresDate, &schedule.Currency, &schedule.TimeZone); err != nil {
		return model.TOUSchedule{}, mapPostgresError(err)
	}

	periods, err := p.getPeriods(ctx, scheduleID)
	if err != nil {
		return model.TOUSchedule{}, err
	}
	schedule.Periods = periods
	return schedule, nil
}

func (p *Postgres) getPeriods(ctx context.Context, scheduleID string) ([]model.PricingPeriod, error) {
	query := `
		SELECT to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), price_per_kwh::text
		FROM tou_periods
		WHERE schedule_id = $1::uuid
		ORDER BY start_time`
	rows, err := p.db.QueryContext(ctx, query, scheduleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var periods []model.PricingPeriod
	for rows.Next() {
		var period model.PricingPeriod
		if err := rows.Scan(&period.StartTime, &period.EndTime, &period.PricePerKWh); err != nil {
			return nil, err
		}
		periods = append(periods, period)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return periods, nil
}

func replaceSchedule(ctx context.Context, tx *sql.Tx, schedule model.TOUSchedule) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM charging_stations WHERE charger_id = $1)`, schedule.ChargerID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: charger %q", service.ErrNotFound, schedule.ChargerID)
	}

	var expiresDate any
	if schedule.ExpiresDate != "" {
		expiresDate = schedule.ExpiresDate
	}

	var scheduleID string
	query := `
		INSERT INTO tou_schedules (charger_id, effective_date, expires_date, currency)
		VALUES ($1, $2::date, $3::date, $4)
		RETURNING schedule_id::text`
	if err := tx.QueryRowContext(ctx, query, schedule.ChargerID, schedule.EffectiveDate, expiresDate, schedule.Currency).Scan(&scheduleID); err != nil {
		return mapPostgresError(err)
	}

	insertPeriod := `
		INSERT INTO tou_periods (schedule_id, start_time, end_time, price_per_kwh)
		VALUES ($1::uuid, $2::time, $3::time, $4::numeric)`
	for _, period := range schedule.Periods {
		if _, err := tx.ExecContext(ctx, insertPeriod, scheduleID, period.StartTime, period.EndTime, period.PricePerKWh); err != nil {
			return mapPostgresError(err)
		}
	}
	return nil
}

func mapPostgresError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrNotFound
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code.Name() {
		case "unique_violation", "foreign_key_violation", "check_violation", "invalid_text_representation":
			return fmt.Errorf("%w: %s", service.ErrInvalid, pqErr.Message)
		}
	}
	return err
}
