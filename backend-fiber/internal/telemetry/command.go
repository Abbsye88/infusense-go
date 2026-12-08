package telemetry

import (
	"encoding/json"
	"errors"
	"math"
)

// Batas sama dengan firmware: target 1..200 TPM; servo 0..180 derajat
// (SUDUT_BUKA_PENUH = 0 .. SUDUT_TUTUP_PENUH = 180).
const (
	MinTargetTPM = 1
	MaxTargetTPM = 200
	MinServoDeg  = 0
	MaxServoDeg  = 180

	// Beban referensi kalibrasi: > 0 dan tidak melebihi kapasitas load cell
	// (MAX_GRAM = 5000 di firmware).
	MaxCalibrateGram = 5000.0
)

type CommandRequest struct {
	TargetRateTPM *int
	ServoPosition *int
	Action        string
	AutoMode      *bool
	// CalibrateGram melengkapi Action == "CALIBRATE" (massa beban referensi, gram).
	// Ini parameter, bukan perintah tersendiri, jadi tidak dihitung pada aturan "tepat satu perintah".
	CalibrateGram *float64
}

// IsCalibrationAction: aksi yang mengubah titik nol / faktor kalibrasi load cell.
// Handler hanya meneruskannya saat perangkat online; handler juga membatasi siapa yang boleh memanggilnya.
func IsCalibrationAction(action string) bool {
	return action == "ZERO" || action == "CALIBRATE"
}

// BuildCommand membuat JSON untuk topic <prefix>/<kode>/command.
// Tepat SATU jenis perintah per request.
//
// ZERO dan CALIBRATE boleh lewat web, tetapi ketat: CALIBRATE wajib membawa massa beban
// referensi 0 < g <= 5000, dan hanya pemilik perangkat atau admin yang boleh memanggilnya (dicek di handler).
// faktor_tetes dan batas_habis tetap TIDAK diekspos.
func BuildCommand(r CommandRequest) ([]byte, error) {
	n := 0
	if r.TargetRateTPM != nil {
		n++
	}
	if r.ServoPosition != nil {
		n++
	}
	if r.Action != "" {
		n++
	}
	if r.AutoMode != nil {
		n++
	}
	if n != 1 {
		return nil, errors.New("kirim tepat satu perintah: target_rate_tpm, servo_position, action, atau auto_mode")
	}
	if r.CalibrateGram != nil && r.Action != "CALIBRATE" {
		return nil, errors.New("calibrate_gram hanya untuk action CALIBRATE")
	}

	switch {
	case r.TargetRateTPM != nil:
		v := *r.TargetRateTPM
		if v < MinTargetTPM || v > MaxTargetTPM {
			return nil, errors.New("target_rate_tpm harus 1..200")
		}
		return json.Marshal(map[string]any{"target_tpm": v})
	case r.ServoPosition != nil:
		v := *r.ServoPosition
		if v < MinServoDeg || v > MaxServoDeg {
			return nil, errors.New("servo_position harus 0..180")
		}
		return json.Marshal(map[string]any{"auto_mode": false, "servo_target": v})
	case r.Action != "":
		switch r.Action {
		case "TARE", "EMERGENCY_CLOSE", "ZERO":
			return json.Marshal(map[string]any{"action": r.Action})
		case "CALIBRATE":
			if r.CalibrateGram == nil {
				return nil, errors.New("CALIBRATE wajib menyertakan calibrate_gram (massa beban referensi, gram)")
			}
			g := *r.CalibrateGram
			if math.IsNaN(g) || math.IsInf(g, 0) || g <= 0 || g > MaxCalibrateGram {
				return nil, errors.New("calibrate_gram harus > 0 dan maksimal 5000")
			}
			return json.Marshal(map[string]any{"action": "CALIBRATE", "calibrate_gram": g})
		default:
			return nil, errors.New("action harus TARE, EMERGENCY_CLOSE, ZERO, atau CALIBRATE")
		}
	default:
		if !*r.AutoMode {
			return nil, errors.New("auto_mode=false tidak didukung; pakai servo_position untuk mode manual")
		}
		return json.Marshal(map[string]any{"auto_mode": true})
	}
}
