package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/presto-assignment/tou-pricing/internal/model"
	"github.com/presto-assignment/tou-pricing/internal/service"
	"github.com/presto-assignment/tou-pricing/internal/store"
)

type Handler struct {
	store store.Store
}

func NewHandler(store store.Store) *Handler {
	return &Handler{store: store}
}

func (h *Handler) Routes() http.Handler {
	router := gin.New()
	router.Use(gin.Recovery())

	router.GET("/healthz", h.health)

	v1 := router.Group("/v1")
	v1.POST("/chargers", h.createCharger)
	v1.GET("/chargers/:chargerId/tou-pricing", h.getPricing)
	v1.GET("/chargers/:chargerId/tou-pricing/current", h.getCurrentPricing)
	v1.PUT("/chargers/:chargerId/tou-pricing", h.replacePricing)
	v1.POST("/tou-pricing/bulk", h.bulkReplacePricing)

	return router
}

func (h *Handler) health(c *gin.Context) {
	writeJSON(c, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) createCharger(c *gin.Context) {
	var request model.CreateChargerRequest
	if !decodeJSON(c, &request) {
		return
	}
	charger := model.Charger(request)
	if err := service.ValidateCharger(charger); err != nil {
		writeError(c, err)
		return
	}
	created, err := h.store.CreateCharger(c.Request.Context(), charger)
	if err != nil {
		writeError(c, err)
		return
	}
	writeJSON(c, http.StatusCreated, created)
}

func (h *Handler) getPricing(c *gin.Context) {
	chargerID := c.Param("chargerId")
	date := c.Query("date")
	if date == "" {
		writeError(c, errors.New("invalid request: date query parameter is required"))
		return
	}
	if _, err := service.ParseDate(date); err != nil {
		writeError(c, errors.New("invalid request: date must be YYYY-MM-DD"))
		return
	}
	schedule, err := h.store.GetSchedule(c.Request.Context(), chargerID, date)
	if err != nil {
		writeError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, schedule)
}

func (h *Handler) getCurrentPricing(c *gin.Context) {
	// Get charger ID from params
	chargerID := c.Param("chargerId")
	charger, err := h.store.GetCharger(c.Request.Context(), chargerID)
	if err != nil {
		writeError(c, err)
		return
	}

	location, err := time.LoadLocation(charger.TimeZone)
	if err != nil {
		writeError(c, err)
		return
	}
	now := time.Now().In(location)
	date := c.Query("date")
	if date == "" {
		date = now.Format("2006-01-02")
	}
	clock := c.Query("time")
	if clock == "" {
		clock = now.Format("15:04")
	}
	if _, err := service.ParseDate(date); err != nil {
		writeError(c, errors.New("invalid request: date must be YYYY-MM-DD"))
		return
	}
	schedule, err := h.store.GetSchedule(c.Request.Context(), chargerID, date)
	if err != nil {
		writeError(c, err)
		return
	}
	period, err := service.FindPeriodAt(schedule.Periods, clock)
	if err != nil {
		writeError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, model.CurrentPrice{
		ChargerID:     chargerID,
		Date:          date,
		Time:          clock,
		Currency:      schedule.Currency,
		TimeZone:      schedule.TimeZone,
		PricingPeriod: period,
	})
}

func (h *Handler) replacePricing(c *gin.Context) {
	chargerID := c.Param("chargerId")
	var request model.UpsertPricingRequest
	if !decodeJSON(c, &request) {
		return
	}
	charger, err := h.store.GetCharger(c.Request.Context(), chargerID)
	if err != nil {
		writeError(c, err)
		return
	}
	schedule := model.TOUSchedule{
		ChargerID:     chargerID,
		EffectiveDate: request.EffectiveDate,
		ExpiresDate:   request.ExpiresDate,
		Currency:      request.Currency,
		TimeZone:      charger.TimeZone,
		Periods:       request.Periods,
	}
	if err := service.ValidateSchedule(schedule); err != nil {
		writeError(c, err)
		return
	}
	replaced, err := h.store.ReplaceSchedule(c.Request.Context(), schedule)
	if err != nil {
		writeError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, replaced)
}

func (h *Handler) bulkReplacePricing(c *gin.Context) {
	var request model.BulkPricingRequest
	if !decodeJSON(c, &request) {
		return
	}
	if len(request.ChargerIDs) == 0 {
		writeError(c, errors.New("invalid request: chargerIds must contain at least one charger"))
		return
	}
	baseSchedule := model.TOUSchedule{
		ChargerID:     request.ChargerIDs[0],
		EffectiveDate: request.EffectiveDate,
		ExpiresDate:   request.ExpiresDate,
		Currency:      request.Currency,
		Periods:       request.Periods,
	}
	for _, chargerID := range request.ChargerIDs {
		charger, err := h.store.GetCharger(c.Request.Context(), chargerID)
		if err != nil {
			writeError(c, err)
			return
		}
		baseSchedule.ChargerID = chargerID
		baseSchedule.TimeZone = charger.TimeZone
		if err := service.ValidateSchedule(baseSchedule); err != nil {
			writeError(c, err)
			return
		}
	}

	updated, err := h.store.BulkReplaceSchedule(c.Request.Context(), request.ChargerIDs, baseSchedule)
	if err != nil {
		writeError(c, err)
		return
	}
	writeJSON(c, http.StatusOK, model.BulkPricingResponse{UpdatedChargers: updated})
}

func decodeJSON(c *gin.Context, target any) bool {
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(c, errors.New("invalid request: body must be valid JSON"))
		return false
	}
	return true
}

func writeJSON(c *gin.Context, status int, value any) {
	c.JSON(status, value)
}

func writeError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "internal server error"

	switch {
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
		code = "not_found"
		message = err.Error()
	case errors.Is(err, service.ErrInvalid), strings.HasPrefix(err.Error(), "invalid request"):
		status = http.StatusBadRequest
		code = "invalid_request"
		message = err.Error()
	default:
		message = err.Error()
	}

	writeJSON(c, status, model.ErrorResponse{Error: model.ErrorBody{Code: code, Message: message}})
}
