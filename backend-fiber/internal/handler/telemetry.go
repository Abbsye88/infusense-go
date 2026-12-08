package handler

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"

	"infusense/backend-fiber/internal/model"
)

type latestResponse struct {
	model.SensorReading
	Online   bool      `json:"online"`
	LastSeen time.Time `json:"last_seen"`
}

// GET /api/devices/:id/latest
// Telemetri terbaru: dari memori (data live dari MQTT) bila ada, kalau tidak dari baris terakhir
// di database. Online = data lebih baru dari OnlineWindow.
func (h *Handler) Latest(c fiber.Ctx) error {
	d := h.loadDevice(c)
	if d == nil {
		return nil
	}
	if h.Live != nil {
		if r, seen, ok := h.Live.Latest(d.DeviceCode); ok {
			return c.JSON(latestResponse{SensorReading: r, Online: time.Since(seen) < OnlineWindow, LastSeen: seen})
		}
	}
	var row model.SensorReading
	if err := h.DB.Where("device_code = ?", d.DeviceCode).Order("recorded_at DESC").Take(&row).Error; err != nil {
		return c.JSON(fiber.Map{"online": false, "last_seen": nil})
	}
	return c.JSON(latestResponse{SensorReading: row, Online: time.Since(row.RecordedAt) < OnlineWindow, LastSeen: row.RecordedAt})
}

// GET /api/devices/:id/commands : 20 perintah terakhir.
func (h *Handler) Commands(c fiber.Ctx) error {
	d := h.loadDevice(c)
	if d == nil {
		return nil
	}
	rows := []model.ControlCommand{}
	if err := h.DB.Where("device_code = ?", d.DeviceCode).Order("id DESC").Limit(20).Find(&rows).Error; err != nil {
		return dbErr(c, err)
	}
	return c.JSON(rows)
}

// GET /api/sessions/:id/readings?limit=
func (h *Handler) Readings(c fiber.Ctx) error {
	s, _ := h.loadSession(c)
	if s == nil {
		return nil
	}
	limit := 100
	if q := c.Query("limit"); q != "" {
		n, _ := strconv.Atoi(q)
		limit = n
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 500 {
		limit = 500
	}
	rows := []model.SensorReading{}
	if err := h.DB.Where("session_id = ?", s.ID).Order("recorded_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		return dbErr(c, err)
	}
	return c.JSON(rows)
}

// GET /api/sessions/:id/statistics
func (h *Handler) Statistics(c fiber.Ctx) error {
	s, _ := h.loadSession(c)
	if s == nil {
		return nil
	}
	var result struct {
		AverageRate  float64 `json:"average_rate_tpm"`
		LatestWeight float64 `json:"latest_weight_gram"`
		LatestGross  float64 `json:"latest_gross_gram"`
		FirstGross   float64 `json:"first_gross_gram"` // berat total di awal sesi: acuan perkiraan sisa cairan
		TotalDrops   uint64  `json:"total_drops"`
		ReadingCount int64   `json:"reading_count"`
	}
	h.DB.Model(&model.SensorReading{}).Where("session_id = ?", s.ID).
		Select("COALESCE(AVG(drop_rate_tpm),0) as average_rate, COUNT(*) as reading_count").Scan(&result)
	var latest, first model.SensorReading
	if h.DB.Where("session_id = ?", s.ID).Order("recorded_at DESC").Take(&latest).Error == nil {
		result.LatestWeight, result.LatestGross, result.TotalDrops = latest.WeightGram, latest.GrossGram, latest.TotalDrops
	}
	if h.DB.Where("session_id = ?", s.ID).Order("recorded_at ASC").Take(&first).Error == nil {
		result.FirstGross = first.GrossGram
	}
	return c.JSON(result)
}
