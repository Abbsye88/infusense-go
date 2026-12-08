// Package telemetry menerjemahkan payload MQTT firmware ESP32 <-> model InfusesHub.
// Sengaja tanpa dependency eksternal supaya mudah dites.
package telemetry

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"infusense/backend-fiber/internal/model"
)

// Kode perangkat dipakai langsung sebagai segmen topic MQTT, jadi dibatasi ketat
// (mencegah '/', '+', '#' menyusup ke topic).
var deviceCodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func ValidDeviceCode(code string) bool { return deviceCodeRe.MatchString(code) }

// firmwarePayload = JSON dari publishTelemetryMQTT() di firmware.
type firmwarePayload struct {
	DeviceID    string  `json:"device_id"`
	ActualTPM   float64 `json:"actual_tpm"`
	TargetTPM   int     `json:"target_tpm"`
	MLJam       float64 `json:"ml_jam"`
	TotalTetes  uint64  `json:"total_tetes"`
	ServoPos    int     `json:"servo_pos"`
	AutoMode    bool    `json:"auto_mode"`
	StatusStr   string  `json:"status_str"`
	BeratTampil float64 `json:"berat_tampil"`
	Gross       float64 `json:"gross"`
	RawNet      int64   `json:"raw_net"`
	CalFactor   float64 `json:"cal_factor"`
	WeightOK    bool    `json:"weight_ok"`
	Overload    bool    `json:"overload"`
	AlarmHabis  bool    `json:"alarm_habis"`

	// Pointer: bedakan "tidak dikirim" (firmware lama) dari nilai 0 / false.
	PersenCairan    *float64 `json:"persen_cairan"`
	KapasitasCairan *float64 `json:"kapasitas_cairan"`
	Led             string   `json:"led"`
	Buzzer          *bool    `json:"buzzer"`
}

// Batas kapasitas cairan yang masuk akal = kapasitas load cell (MAX_GRAM = 5000 di firmware).
const maxFluidCapacity = 5000.0

// DeviceFromTopic mengambil kode perangkat dari "<prefix>/<kode>/telemetry".
func DeviceFromTopic(prefix, topic string) (string, bool) {
	p := strings.Split(topic, "/")
	if len(p) != 3 || p[0] != prefix || p[2] != "telemetry" || !ValidDeviceCode(p[1]) {
		return "", false
	}
	return p[1], true
}

// MapTelemetry mengubah payload firmware jadi SensorReading.
// deviceCode berasal dari TOPIC dan dianggap otoritatif.
func MapTelemetry(deviceCode string, sessionID uint, payload []byte, now time.Time) (model.SensorReading, error) {
	var p firmwarePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return model.SensorReading{}, fmt.Errorf("payload bukan JSON valid: %w", err)
	}
	if p.DeviceID != "" && p.DeviceID != deviceCode {
		return model.SensorReading{}, errors.New("device_id di payload tidak sama dengan topic")
	}
	if math.IsNaN(p.ActualTPM) || p.ActualTPM < 0 || p.ActualTPM > 300 {
		return model.SensorReading{}, errors.New("actual_tpm di luar jangkauan 0..300")
	}
	if p.ServoPos < 0 || p.ServoPos > 180 {
		return model.SensorReading{}, errors.New("servo_pos di luar jangkauan 0..180")
	}
	if p.PersenCairan != nil && (math.IsNaN(*p.PersenCairan) || *p.PersenCairan < 0 || *p.PersenCairan > 100) {
		return model.SensorReading{}, errors.New("persen_cairan di luar jangkauan 0..100")
	}
	if p.KapasitasCairan != nil && (math.IsNaN(*p.KapasitasCairan) || *p.KapasitasCairan <= 0 || *p.KapasitasCairan > maxFluidCapacity) {
		return model.SensorReading{}, errors.New("kapasitas_cairan di luar jangkauan (0..5000]")
	}
	switch p.Led {
	case "", "off", "hijau", "kuning", "merah":
	default:
		return model.SensorReading{}, errors.New("led harus off, hijau, kuning, atau merah")
	}
	return model.SensorReading{
		SessionID:     sessionID,
		DeviceCode:    deviceCode,
		WeightGram:    p.BeratTampil,
		GrossGram:     p.Gross,
		DropRateTPM:   int(math.Round(p.ActualTPM)),
		RawValue:      p.RawNet,
		CalFactor:     p.CalFactor,
		Stable:        p.StatusStr == "Stabil",
		ServoPosition: p.ServoPos,
		RecordedAt:    now,
		TargetTPM:     p.TargetTPM,
		MLPerHour:     p.MLJam,
		TotalDrops:    p.TotalTetes,
		StatusText:    p.StatusStr,
		AutoMode:      p.AutoMode,
		WeightOK:      p.WeightOK,
		Overload:      p.Overload,
		AlarmEmpty:    p.AlarmHabis,
		FluidPercent:  p.PersenCairan,
		FluidCapacity: p.KapasitasCairan,
		LedState:      p.Led,
		BuzzerOn:      p.Buzzer,
	}, nil
}
