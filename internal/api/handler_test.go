package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/presto-assignment/tou-pricing/internal/model"
	"github.com/presto-assignment/tou-pricing/internal/service"
)

type fakeStore struct {
	chargers  map[string]model.Charger
	schedules map[string]model.TOUSchedule
}

func newFakeStore() *fakeStore {
	return &fakeStore{chargers: map[string]model.Charger{}, schedules: map[string]model.TOUSchedule{}}
}

func (f *fakeStore) CreateCharger(_ context.Context, charger model.Charger) (model.Charger, error) {
	f.chargers[charger.ID] = charger
	return charger, nil
}

func (f *fakeStore) GetCharger(_ context.Context, chargerID string) (model.Charger, error) {
	charger, ok := f.chargers[chargerID]
	if !ok {
		return model.Charger{}, service.ErrNotFound
	}
	return charger, nil
}

func (f *fakeStore) ReplaceSchedule(_ context.Context, schedule model.TOUSchedule) (model.TOUSchedule, error) {
	f.schedules[schedule.ChargerID] = schedule
	return schedule, nil
}

func (f *fakeStore) BulkReplaceSchedule(_ context.Context, chargerIDs []string, schedule model.TOUSchedule) ([]string, error) {
	for _, chargerID := range chargerIDs {
		current := schedule
		current.ChargerID = chargerID
		f.schedules[chargerID] = current
	}
	return chargerIDs, nil
}

func (f *fakeStore) GetSchedule(_ context.Context, chargerID string, _ string) (model.TOUSchedule, error) {
	schedule, ok := f.schedules[chargerID]
	if !ok {
		return model.TOUSchedule{}, service.ErrNotFound
	}
	return schedule, nil
}

func TestCreateCharger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(newFakeStore()).Routes()
	body := `{"id":"charger-1","name":"Garage Charger","timeZone":"America/New_York"}`
	request := httptest.NewRequest(http.MethodPost, "/v1/chargers", bytes.NewBufferString(body))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
}

func TestCurrentPricing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := newFakeStore()
	fake.chargers["charger-1"] = model.Charger{ID: "charger-1", Name: "Garage Charger", TimeZone: "America/New_York"}
	fake.schedules["charger-1"] = model.TOUSchedule{
		ChargerID:     "charger-1",
		EffectiveDate: "2026-05-01",
		Currency:      "USD",
		TimeZone:      "America/New_York",
		Periods: []model.PricingPeriod{
			{StartTime: "00:00", EndTime: "06:00", PricePerKWh: "0.1500"},
			{StartTime: "06:00", EndTime: "00:00", PricePerKWh: "0.2000"},
		},
	}
	handler := NewHandler(fake).Routes()
	request := httptest.NewRequest(http.MethodGet, "/v1/chargers/charger-1/tou-pricing/current?date=2026-05-06&time=05:59", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response model.CurrentPrice
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if response.PricingPeriod.PricePerKWh != "0.1500" {
		t.Fatalf("price = %s, want 0.1500", response.PricingPeriod.PricePerKWh)
	}
}
