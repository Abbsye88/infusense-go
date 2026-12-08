package handler

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"

	"infusense/backend-fiber/internal/model"
	"infusense/backend-fiber/internal/telemetry"
)

// POST /api/devices/:id/commands : kirim SATU perintah ke ESP32 lewat MQTT.
//
// Batasnya sama dengan batas mekanis firmware (servo 0..180, target 1..200 TPM, beban kalibrasi
// <= 5000 g). Status "sent" = broker menerima pesan; BUKAN bukti perangkat menjalankannya.
// Konfirmasi terlihat di telemetri berikutnya (mis. target_tpm / auto_mode berubah).
func (h *Handler) SendCommand(c fiber.Ctx) error {
	d := h.loadDevice(c)
	if d == nil {
		return nil
	}
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()

	var target, servo *int
	var autoMode *bool
	var gram *float64
	action := ""

	if n, st := b.integer("target_rate_tpm"); st == fOK {
		if n < telemetry.MinTargetTPM || n > telemetry.MaxTargetTPM {
			v.add("target_rate_tpm", "Target TPM harus antara 1 dan 200.")
		} else {
			target = &n
		}
	} else if st == fBad {
		v.add("target_rate_tpm", "Target TPM harus berupa bilangan bulat.")
	}

	if n, st := b.integer("servo_position"); st == fOK {
		if n < telemetry.MinServoDeg || n > telemetry.MaxServoDeg {
			v.add("servo_position", "Posisi servo harus antara 0 dan 180 derajat.")
		} else {
			servo = &n
		}
	} else if st == fBad {
		v.add("servo_position", "Posisi servo harus berupa bilangan bulat.")
	}

	if s, st := b.str("action"); st == fOK {
		switch s {
		case "TARE", "EMERGENCY_CLOSE", "ZERO", "CALIBRATE":
			action = s
		default:
			v.add("action", "Aksi harus TARE, EMERGENCY_CLOSE, ZERO, atau CALIBRATE.")
		}
	} else if st == fBad {
		v.add("action", "Aksi harus berupa teks.")
	}

	if bv, st := b.boolean("auto_mode"); st == fOK {
		autoMode = &bv
	} else if st == fBad {
		v.add("auto_mode", "auto_mode harus true atau false.")
	}

	// calibrate_gram: massa beban referensi (gram), parameter milik action CALIBRATE.
	if f, st := b.num("calibrate_gram"); st == fOK {
		if f <= 0 || f > telemetry.MaxCalibrateGram {
			v.add("calibrate_gram", "calibrate_gram harus > 0 dan maksimal 5000.")
		} else {
			gram = &f
		}
	} else if st == fBad {
		v.add("calibrate_gram", "calibrate_gram harus berupa angka.")
	}
	if v.any() {
		return v.respond(c)
	}

	count := 0
	if target != nil {
		count++
	}
	if servo != nil {
		count++
	}
	if action != "" {
		count++
	}
	if autoMode != nil {
		count++
	}

	// auto_mode=true  : "kembali ke otomatis" (satu-satunya bentuk yang diteruskan ke perangkat).
	// auto_mode=false : artinya "mode manual", yang sudah tersirat pada servo_position / EMERGENCY_CLOSE.
	//                   Frontend lama mengirimnya bersama perintah servo, jadi diabaikan bila ada
	//                   perintah lain. Sendirian ia tidak punya arti, maka ditolak dengan pesan jelas.
	if autoMode != nil && !*autoMode {
		if count > 1 {
			autoMode = nil
			count--
		} else {
			return msg(c, 422, "Mode manual diatur lewat servo_position (0-180 derajat), bukan auto_mode=false.")
		}
	}
	if count != 1 {
		return msg(c, 422, "Kirim tepat satu perintah: target_rate_tpm, servo_position, action, atau auto_mode.")
	}

	if action == "CALIBRATE" {
		if gram == nil {
			return msg(c, 422, "CALIBRATE wajib menyertakan calibrate_gram (massa beban referensi, gram).")
		}
	} else if gram != nil {
		return msg(c, 422, "calibrate_gram hanya untuk action CALIBRATE.")
	}

	sessionID := h.activeSessionID(d.ID)

	// Mengubah titik nol/faktor kalibrasi di tengah sesi merusak perkiraan sisa cairan
	// (selisih berat dihitung dari satu kalibrasi yang sama sepanjang sesi).
	isCalibration := telemetry.IsCalibrationAction(action)
	if isCalibration && sessionID > 0 {
		return msg(c, 422, "Perangkat sedang punya sesi infus aktif. Selesaikan sesi dulu sebelum kalibrasi.")
	}

	payload, err := telemetry.BuildCommand(telemetry.CommandRequest{
		TargetRateTPM: target, ServoPosition: servo, Action: action, AutoMode: autoMode, CalibrateGram: gram,
	})
	if err != nil {
		return msg(c, 422, err.Error())
	}

	// ZERO/CALIBRATE mengubah kalibrasi yang tersimpan di flash perangkat. Perintah yang hilang
	// diam-diam karena perangkat offline menyesatkan, jadi hanya diteruskan bila telemetri segar.
	if isCalibration {
		online := false
		if h.Live != nil {
			if _, seen, ok := h.Live.Latest(d.DeviceCode); ok && time.Since(seen) < OnlineWindow {
				online = true
			}
		}
		if !online {
			return msg(c, 409, "Perangkat sedang offline. Kalibrasi hanya bisa dikirim saat perangkat mengirim data.")
		}
	}

	cmd := model.ControlCommand{SessionID: sessionID, DeviceCode: d.DeviceCode, Action: action, Payload: string(payload), Status: "failed"}
	if target != nil {
		cmd.TargetRateTPM = *target
	}
	if servo != nil {
		cmd.ServoPosition = *servo
	}

	var sendErr error
	if h.Cmd == nil {
		sendErr = errors.New("MQTT tidak dikonfigurasi di server")
	} else {
		sendErr = h.Cmd.PublishCommand(d.DeviceCode, payload)
	}
	if sendErr == nil {
		cmd.Status = "sent"
	}
	if err := h.DB.Create(&cmd).Error; err != nil {
		return dbErr(c, err)
	}
	if sendErr != nil {
		return c.Status(502).JSON(fiber.Map{"message": "gagal mengirim perintah ke perangkat: " + sendErr.Error(), "command": cmd})
	}
	return c.Status(201).JSON(cmd)
}
