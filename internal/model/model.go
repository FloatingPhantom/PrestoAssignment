package model

type Charger struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Latitude  string `json:"latitude,omitempty"`
	Longitude string `json:"longitude,omitempty"`
	TimeZone  string `json:"timeZone"`
}

type PricingPeriod struct {
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	PricePerKWh string `json:"pricePerKwh"`
}

type TOUSchedule struct {
	ChargerID     string          `json:"chargerId"`
	EffectiveDate string          `json:"effectiveDate"`
	ExpiresDate   string          `json:"expiresDate,omitempty"`
	Currency      string          `json:"currency"`
	TimeZone      string          `json:"timeZone"`
	Periods       []PricingPeriod `json:"periods"`
}

type CurrentPrice struct {
	ChargerID     string        `json:"chargerId"`
	Date          string        `json:"date"`
	Time          string        `json:"time"`
	Currency      string        `json:"currency"`
	TimeZone      string        `json:"timeZone"`
	PricingPeriod PricingPeriod `json:"pricingPeriod"`
}

type CreateChargerRequest struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Latitude  string `json:"latitude,omitempty"`
	Longitude string `json:"longitude,omitempty"`
	TimeZone  string `json:"timeZone"`
}

type UpsertPricingRequest struct {
	EffectiveDate string          `json:"effectiveDate"`
	ExpiresDate   string          `json:"expiresDate,omitempty"`
	Currency      string          `json:"currency"`
	Periods       []PricingPeriod `json:"periods"`
}

type BulkPricingRequest struct {
	ChargerIDs    []string        `json:"chargerIds"`
	EffectiveDate string          `json:"effectiveDate"`
	ExpiresDate   string          `json:"expiresDate,omitempty"`
	Currency      string          `json:"currency"`
	Periods       []PricingPeriod `json:"periods"`
}

type BulkPricingResponse struct {
	UpdatedChargers []string `json:"updatedChargers"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
