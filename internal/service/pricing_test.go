package service

import (
	"errors"
	"testing"

	"github.com/presto-assignment/tou-pricing/internal/model"
)

func TestValidatePeriodsAcceptsFullDaySchedule(t *testing.T) {
	periods := samplePeriods()
	if err := ValidatePeriods(periods); err != nil {
		t.Fatalf("ValidatePeriods() error = %v", err)
	}
}

func TestValidatePeriodsRejectsGap(t *testing.T) {
	periods := []model.PricingPeriod{
		{StartTime: "00:00", EndTime: "06:00", PricePerKWh: "0.1500"},
		{StartTime: "07:00", EndTime: "00:00", PricePerKWh: "0.2000"},
	}
	err := ValidatePeriods(periods)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("ValidatePeriods() error = %v, want ErrInvalid", err)
	}
}

func TestValidatePeriodsRejectsOverlap(t *testing.T) {
	periods := []model.PricingPeriod{
		{StartTime: "00:00", EndTime: "06:00", PricePerKWh: "0.1500"},
		{StartTime: "05:00", EndTime: "00:00", PricePerKWh: "0.2000"},
	}
	err := ValidatePeriods(periods)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("ValidatePeriods() error = %v, want ErrInvalid", err)
	}
}

func TestFindPeriodAtHandlesMidnightWrap(t *testing.T) {
	period, err := FindPeriodAt(samplePeriods(), "23:59")
	if err != nil {
		t.Fatalf("FindPeriodAt() error = %v", err)
	}
	if period.StartTime != "22:00" || period.EndTime != "00:00" {
		t.Fatalf("FindPeriodAt() period = %+v, want 22:00-00:00", period)
	}
}

func TestValidatePriceRejectsFloatingPrecisionBeyondScale(t *testing.T) {
	err := ValidatePrice("0.12345")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("ValidatePrice() error = %v, want ErrInvalid", err)
	}
}

func samplePeriods() []model.PricingPeriod {
	return []model.PricingPeriod{
		{StartTime: "00:00", EndTime: "06:00", PricePerKWh: "0.1500"},
		{StartTime: "06:00", EndTime: "12:00", PricePerKWh: "0.2000"},
		{StartTime: "12:00", EndTime: "14:00", PricePerKWh: "0.2500"},
		{StartTime: "14:00", EndTime: "18:00", PricePerKWh: "0.3000"},
		{StartTime: "18:00", EndTime: "20:00", PricePerKWh: "0.2500"},
		{StartTime: "20:00", EndTime: "22:00", PricePerKWh: "0.2000"},
		{StartTime: "22:00", EndTime: "00:00", PricePerKWh: "0.1500"},
	}
}
