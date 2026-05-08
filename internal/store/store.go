package store

import (
	"context"

	"github.com/presto-assignment/tou-pricing/internal/model"
)

type Store interface {
	CreateCharger(ctx context.Context, charger model.Charger) (model.Charger, error)
	GetCharger(ctx context.Context, chargerID string) (model.Charger, error)
	ReplaceSchedule(ctx context.Context, schedule model.TOUSchedule) (model.TOUSchedule, error)
	BulkReplaceSchedule(ctx context.Context, chargerIDs []string, schedule model.TOUSchedule) ([]string, error)
	GetSchedule(ctx context.Context, chargerID string, date string) (model.TOUSchedule, error)
}
