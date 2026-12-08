package telemetry

import (
	"encoding/json"
	"testing"
	"time"
)

// Bentuk keluaran publishTelemetryMQTT() di firmware (ArduinoJson).
const firmwareSample = `{"device_id":"ESP32-INFUS01","actual_tpm":19.6,"target_tpm":20,"ml_jam":58.8,"interval_ms":3061,"total_tetes":412,"servo_pos":64,"servo_target":64,"auto_mode":true,"status_str":"Stabil","berat_tampil":351.4,"gross":398.2,"persen_cairan":69.6,"kapasitas_cairan":500,"raw_net":-83211,"cal_factor":417.25,"batas_habis":50,"faktor_tetes":20,"weight_ok":true,"overload":false,"alarm_habis":false,"armed":true,"led":"hijau","buzzer":false}`

func TestMapTelemetry_FirmwareSample(t *testing.T) {
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	r, err := MapTelemetry("ESP32-INFUS01", 7, []byte(firmwareSample), now)
	if err != nil {
		t.Fatal(err)
	}
	if r.SessionID != 7 || r.DeviceCode != "ESP32-INFUS01" || !r.RecordedAt.Equal(now) {
		t.Fatalf("identitas salah: %+v", r)
	}
	if r.DropRateTPM != 20 {
		t.Errorf("DropRateTPM=%d want 20", r.DropRateTPM)
	}
	if r.WeightGram != 351.4 || r.GrossGram != 398.2 {
		t.Errorf("berat salah: %v %v", r.WeightGram, r.GrossGram)
	}
	if r.CalFactor != 417.25 {
		t.Errorf("CalFactor=%v want 417.25", r.CalFactor)
	}
	if r.ServoPosition != 64 || r.TargetTPM != 20 || r.TotalDrops != 412 || r.RawValue != -83211 {
		t.Errorf("field numerik salah: %+v", r)
	}
	if !r.Stable || !r.AutoMode || !r.WeightOK || r.Overload || r.AlarmEmpty || r.StatusText != "Stabil" {
		t.Errorf("flag salah: %+v", r)
	}
	if r.FluidPercent == nil || *r.FluidPercent != 69.6 || r.FluidCapacity == nil || *r.FluidCapacity != 500 {
		t.Errorf("persen/kapasitas cairan salah: %+v %+v", r.FluidPercent, r.FluidCapacity)
	}
	if r.LedState != "hijau" || r.BuzzerOn == nil || *r.BuzzerOn {
		t.Errorf("indikator salah: led=%q buzzer=%v", r.LedState, r.BuzzerOn)
	}
}

// Firmware lama tidak mengirim field indikator: harus terbaca "tidak diketahui" (nil/kosong), bukan 0/false.
func TestMapTelemetry_OldFirmwareWithoutIndicator(t *testing.T) {
	r, err := MapTelemetry("X1", 0, []byte(`{"actual_tpm":20,"servo_pos":50,"status_str":"Stabil"}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if r.FluidPercent != nil || r.FluidCapacity != nil || r.LedState != "" || r.BuzzerOn != nil {
		t.Errorf("seharusnya tidak diketahui: %+v", r)
	}
}

func TestMapTelemetry_IndicatorValues(t *testing.T) {
	r, err := MapTelemetry("X1", 0, []byte(`{"actual_tpm":20,"servo_pos":0,"persen_cairan":0,"led":"merah","buzzer":true}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// 0% adalah nilai nyata (bukan "tidak ada"), dan servo 0 derajat (buka penuh) valid.
	if r.FluidPercent == nil || *r.FluidPercent != 0 || r.LedState != "merah" || r.BuzzerOn == nil || !*r.BuzzerOn || r.ServoPosition != 0 {
		t.Errorf("salah: %+v", r)
	}
}

func TestMapTelemetry_Rejects(t *testing.T) {
	cases := map[string]string{
		"bukan json":      `{oops`,
		"device_id beda":  `{"device_id":"HACKER","actual_tpm":10,"servo_pos":50}`,
		"tpm negatif":     `{"actual_tpm":-1,"servo_pos":50}`,
		"tpm kebesaran":   `{"actual_tpm":999,"servo_pos":50}`,
		"servo kebesaran": `{"actual_tpm":10,"servo_pos":181}`,
		"servo negatif":   `{"actual_tpm":10,"servo_pos":-1}`,
		"persen > 100":    `{"actual_tpm":10,"servo_pos":50,"persen_cairan":100.1}`,
		"persen negatif":  `{"actual_tpm":10,"servo_pos":50,"persen_cairan":-1}`,
		"kapasitas nol":   `{"actual_tpm":10,"servo_pos":50,"kapasitas_cairan":0}`,
		"kapasitas besar": `{"actual_tpm":10,"servo_pos":50,"kapasitas_cairan":5000.1}`,
		"led tak dikenal": `{"actual_tpm":10,"servo_pos":50,"led":"biru"}`,
	}
	for name, body := range cases {
		if _, err := MapTelemetry("ESP32-INFUS01", 0, []byte(body), time.Now()); err == nil {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}
}

func TestMapTelemetry_StatusNotStable(t *testing.T) {
	r, err := MapTelemetry("X1", 0, []byte(`{"actual_tpm":30,"servo_pos":50,"status_str":"Cepat"}`), time.Now())
	if err != nil || r.Stable {
		t.Fatalf("err=%v stable=%v", err, r.Stable)
	}
}

func TestDeviceFromTopic(t *testing.T) {
	if got, ok := DeviceFromTopic("infusense", "infusense/ESP32-INFUS01/telemetry"); !ok || got != "ESP32-INFUS01" {
		t.Errorf("topic valid ditolak: %q %v", got, ok)
	}
	bad := []string{
		"infusense/ESP32-INFUS01/command", "other/ESP32-INFUS01/telemetry",
		"infusense//telemetry", "infusense/a/b/telemetry", "infusense/a+b/telemetry", "telemetry",
	}
	for _, topic := range bad {
		if _, ok := DeviceFromTopic("infusense", topic); ok {
			t.Errorf("%q seharusnya ditolak", topic)
		}
	}
}

func TestValidDeviceCode(t *testing.T) {
	for _, c := range []string{"ESP32-INFUS01", "SH_001", "a"} {
		if !ValidDeviceCode(c) {
			t.Errorf("%q harusnya valid", c)
		}
	}
	for _, c := range []string{"", "a/b", "a+b", "a#", "spasi x", "x\n"} {
		if ValidDeviceCode(c) {
			t.Errorf("%q harusnya ditolak", c)
		}
	}
}

func ip(v int) *int         { return &v }
func bp(v bool) *bool       { return &v }
func fp(v float64) *float64 { return &v }

func TestBuildCommand(t *testing.T) {
	cases := []struct {
		name string
		req  CommandRequest
		want string // "" = harus error
	}{
		{"target", CommandRequest{TargetRateTPM: ip(30)}, `{"target_tpm":30}`},
		{"target min", CommandRequest{TargetRateTPM: ip(1)}, `{"target_tpm":1}`},
		{"target max", CommandRequest{TargetRateTPM: ip(200)}, `{"target_tpm":200}`},
		{"target 0", CommandRequest{TargetRateTPM: ip(0)}, ""},
		{"target 201", CommandRequest{TargetRateTPM: ip(201)}, ""},
		{"servo ok", CommandRequest{ServoPosition: ip(60)}, `{"auto_mode":false,"servo_target":60}`},
		{"servo 0 (buka penuh)", CommandRequest{ServoPosition: ip(0)}, `{"auto_mode":false,"servo_target":0}`},
		{"servo 180 (tutup penuh)", CommandRequest{ServoPosition: ip(180)}, `{"auto_mode":false,"servo_target":180}`},
		{"servo -1", CommandRequest{ServoPosition: ip(-1)}, ""},
		{"servo 181", CommandRequest{ServoPosition: ip(181)}, ""},
		{"tare", CommandRequest{Action: "TARE"}, `{"action":"TARE"}`},
		{"emergency", CommandRequest{Action: "EMERGENCY_CLOSE"}, `{"action":"EMERGENCY_CLOSE"}`},
		{"action ngawur", CommandRequest{Action: "FORMAT_DISK"}, ""},
		{"zero", CommandRequest{Action: "ZERO"}, `{"action":"ZERO"}`},
		{"calibrate tanpa gram", CommandRequest{Action: "CALIBRATE"}, ""},
		{"calibrate 500 g", CommandRequest{Action: "CALIBRATE", CalibrateGram: fp(500)}, `{"action":"CALIBRATE","calibrate_gram":500}`},
		{"calibrate desimal", CommandRequest{Action: "CALIBRATE", CalibrateGram: fp(250.5)}, `{"action":"CALIBRATE","calibrate_gram":250.5}`},
		{"calibrate maks", CommandRequest{Action: "CALIBRATE", CalibrateGram: fp(5000)}, `{"action":"CALIBRATE","calibrate_gram":5000}`},
		{"calibrate 0 g", CommandRequest{Action: "CALIBRATE", CalibrateGram: fp(0)}, ""},
		{"calibrate negatif", CommandRequest{Action: "CALIBRATE", CalibrateGram: fp(-10)}, ""},
		{"calibrate di atas kapasitas", CommandRequest{Action: "CALIBRATE", CalibrateGram: fp(5000.1)}, ""},
		{"gram tanpa CALIBRATE", CommandRequest{Action: "TARE", CalibrateGram: fp(500)}, ""},
		{"gram saja", CommandRequest{CalibrateGram: fp(500)}, ""},
		{"resume auto", CommandRequest{AutoMode: bp(true)}, `{"auto_mode":true}`},
		{"auto false", CommandRequest{AutoMode: bp(false)}, ""},
		{"kosong", CommandRequest{}, ""},
		{"dua perintah", CommandRequest{TargetRateTPM: ip(20), Action: "TARE"}, ""},
	}
	for _, c := range cases {
		got, err := BuildCommand(c.req)
		if c.want == "" {
			if err == nil {
				t.Errorf("%s: seharusnya error, dapat %s", c.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !json.Valid(got) || string(got) != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestIsCalibrationAction(t *testing.T) {
	for _, a := range []string{"ZERO", "CALIBRATE"} {
		if !IsCalibrationAction(a) {
			t.Errorf("%s harusnya aksi kalibrasi", a)
		}
	}
	for _, a := range []string{"", "TARE", "EMERGENCY_CLOSE"} {
		if IsCalibrationAction(a) {
			t.Errorf("%q bukan aksi kalibrasi", a)
		}
	}
}
