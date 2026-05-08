package service

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/presto-assignment/tou-pricing/internal/model"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrInvalid    = errors.New("invalid request")
	timePattern   = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)
	pricePattern  = regexp.MustCompile(`^\d+(\.\d{1,4})?$`)
	currencyCodes = regexp.MustCompile(`^[A-Z]{3}$`)
)

func ValidateCharger(charger model.Charger) error {
	if strings.TrimSpace(charger.ID) == "" {
		return fmt.Errorf("%w: charger id is required", ErrInvalid)
	}
	if strings.TrimSpace(charger.Name) == "" {
		return fmt.Errorf("%w: charger name is required", ErrInvalid)
	}
	if err := ValidateTimeZone(charger.TimeZone); err != nil {
		return err
	}
	return nil
}

func ValidateTimeZone(timeZone string) error {
	if strings.TrimSpace(timeZone) == "" {
		return fmt.Errorf("%w: timeZone is required", ErrInvalid)
	}
	if _, err := time.LoadLocation(timeZone); err != nil {
		return fmt.Errorf("%w: invalid timeZone %q", ErrInvalid, timeZone)
	}
	return nil
}

func ValidateSchedule(schedule model.TOUSchedule) error {
	if strings.TrimSpace(schedule.ChargerID) == "" {
		return fmt.Errorf("%w: chargerId is required", ErrInvalid)
	}
	if _, err := ParseDate(schedule.EffectiveDate); err != nil {
		return fmt.Errorf("%w: effectiveDate must be YYYY-MM-DD", ErrInvalid)
	}
	if schedule.ExpiresDate != "" {
		expires, err := ParseDate(schedule.ExpiresDate)
		if err != nil {
			return fmt.Errorf("%w: expiresDate must be YYYY-MM-DD", ErrInvalid)
		}
		effective, _ := ParseDate(schedule.EffectiveDate)
		if !expires.After(effective) {
			return fmt.Errorf("%w: expiresDate must be after effectiveDate", ErrInvalid)
		}
	}
	if !currencyCodes.MatchString(schedule.Currency) {
		return fmt.Errorf("%w: currency must be a three-letter ISO code", ErrInvalid)
	}
	if err := ValidateTimeZone(schedule.TimeZone); err != nil {
		return err
	}
	return ValidatePeriods(schedule.Periods)
}

func ValidatePeriods(periods []model.PricingPeriod) error {
	if len(periods) == 0 {
		return fmt.Errorf("%w: at least one pricing period is required", ErrInvalid)
	}

	type normalizedPeriod struct {
		start int
		end   int
	}

	normalized := make([]normalizedPeriod, 0, len(periods))
	for _, period := range periods {
		start, err := ParseClock(period.StartTime)
		if err != nil {
			return fmt.Errorf("%w: invalid startTime %q", ErrInvalid, period.StartTime)
		}
		end, err := ParseClock(period.EndTime)
		if err != nil {
			return fmt.Errorf("%w: invalid endTime %q", ErrInvalid, period.EndTime)
		}
		if err := ValidatePrice(period.PricePerKWh); err != nil {
			return err
		}

		adjustedEnd := end
		if adjustedEnd <= start {
			adjustedEnd += minutesPerDay
		}
		normalized = append(normalized, normalizedPeriod{start: start, end: adjustedEnd})
	}

	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i].start < normalized[j].start
	})

	expectedStart := 0
	for _, period := range normalized {
		if period.start != expectedStart {
			return fmt.Errorf("%w: schedule must cover 00:00-00:00 without gaps or overlaps", ErrInvalid)
		}
		expectedStart = period.end
	}
	if expectedStart != minutesPerDay {
		return fmt.Errorf("%w: schedule must cover exactly 24 hours", ErrInvalid)
	}
	return nil
}

func ValidatePrice(price string) error {
	price = strings.TrimSpace(price)
	if !pricePattern.MatchString(price) {
		return fmt.Errorf("%w: pricePerKwh must be a positive decimal with up to four decimal places", ErrInvalid)
	}
	rational, ok := new(big.Rat).SetString(price)
	if !ok || rational.Sign() <= 0 {
		return fmt.Errorf("%w: pricePerKwh must be greater than zero", ErrInvalid)
	}
	return nil
}

func FindPeriodAt(periods []model.PricingPeriod, clock string) (model.PricingPeriod, error) {
	minute, err := ParseClock(clock)
	if err != nil {
		return model.PricingPeriod{}, fmt.Errorf("%w: time must be HH:MM", ErrInvalid)
	}
	for _, period := range periods {
		start, _ := ParseClock(period.StartTime)
		end, _ := ParseClock(period.EndTime)
		if end <= start {
			if minute >= start || minute < end {
				return period, nil
			}
			continue
		}
		if minute >= start && minute < end {
			return period, nil
		}
	}
	return model.PricingPeriod{}, fmt.Errorf("%w: no pricing period for %s", ErrInvalid, clock)
}

func ParseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", value)
}

func ParseClock(value string) (int, error) {
	matches := timePattern.FindStringSubmatch(value)
	if matches == nil {
		return 0, fmt.Errorf("invalid clock")
	}
	hour, _ := strconv.Atoi(matches[1])
	minute, _ := strconv.Atoi(matches[2])
	return hour*60 + minute, nil
}

const minutesPerDay = 24 * 60
