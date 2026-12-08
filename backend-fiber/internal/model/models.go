package model

import "time"

// SensorReading adalah satu baris telemetri dari ESP32 (lewat MQTT, lihat
// internal/telemetry dan docs/mqtt-contract.md). Hanya disimpan saat ada sesi aktif.
type SensorReading struct {
	ID            uint      `json:"id" gorm:"primaryKey"`
	SessionID     uint      `json:"session_id" gorm:"index;not null"`
	DeviceCode    string    `json:"device_code" gorm:"index;size:80;not null"`
	WeightGram    float64   `json:"weight_gram"` // berat bersih setelah tare (berat_tampil)
	GrossGram     float64   `json:"gross_gram"`  // berat total terhadap titik nol saat boot/ZERO (gross)
	DropRateTPM   int       `json:"drop_rate_tpm"`
	RawValue      int64     `json:"raw_value"`
	Stable        bool      `json:"stable"`
	ServoPosition int       `json:"servo_position"`
	RecordedAt    time.Time `json:"recorded_at" gorm:"index"` // waktu server saat data diterima (ESP32 tanpa RTC)
	CreatedAt     time.Time `json:"created_at"`

	TargetTPM  int     `json:"target_tpm"`
	MLPerHour  float64 `json:"ml_per_hour"`
	TotalDrops uint64  `json:"total_drops"`
	StatusText string  `json:"status_text" gorm:"size:30"`
	AutoMode   bool    `json:"auto_mode"`
	WeightOK   bool    `json:"weight_ok"`
	Overload   bool    `json:"overload"`
	AlarmEmpty bool    `json:"alarm_empty"`

	// CalFactor = hitungan raw per gram (cal_factor di firmware). 0 = load cell belum dikalibrasi.
	// Hanya untuk tampilan langsung (halaman Kalibrasi); tidak disimpan ke database.
	CalFactor float64 `json:"cal_factor" gorm:"-"`

	// Indikator di alat (LED + buzzer) dan sisa cairan menurut perangkat. Hanya tampilan langsung, tidak
	// disimpan ke database. Pointer/kosong = firmware lama belum melaporkannya ("tidak diketahui", bukan 0).
	FluidPercent  *float64 `json:"fluid_percent" gorm:"-"`  // persen_cairan, 0..100
	FluidCapacity *float64 `json:"fluid_capacity" gorm:"-"` // kapasitas_cairan (g/mL), acuan persen
	LedState      string   `json:"led_state" gorm:"-"`      // "off" | "hijau" | "kuning" | "merah" | "" (tidak dilaporkan)
	BuzzerOn      *bool    `json:"buzzer_on" gorm:"-"`
}

// ControlCommand adalah catatan perintah yang dikirim ke perangkat lewat MQTT.
// Status: "sent" (broker menerima) atau "failed". "sent" BUKAN bukti perangkat
// menjalankannya; konfirmasinya terlihat di telemetri berikutnya.
type ControlCommand struct {
	ID            uint       `json:"id" gorm:"primaryKey"`
	SessionID     uint       `json:"session_id" gorm:"index"` // 0 = tidak ada sesi aktif
	DeviceCode    string     `json:"device_code" gorm:"index;size:80;not null"`
	TargetRateTPM int        `json:"target_rate_tpm"`
	ServoPosition int        `json:"servo_position"`
	Action        string     `json:"action" gorm:"size:30"`
	Payload       string     `json:"payload" gorm:"size:255"`
	Status        string     `json:"status" gorm:"size:20;default:sent"`
	ExecutedAt    *time.Time `json:"executed_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Alert struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	SessionID uint      `json:"session_id" gorm:"index"`
	Type      string    `json:"type" gorm:"size:50"`
	Message   string    `json:"message" gorm:"size:255"`
	Severity  string    `json:"severity" gorm:"size:20"`
	IsRead    bool      `json:"is_read" gorm:"default:false"`
	CreatedAt time.Time `json:"created_at"`
}

// ---------------------------------------------------------------------------
// Tabel milik web (dulu dikelola Laravel). Skemanya sengaja sama dengan tabel Laravel
// (users, devices, infusion_sessions) sehingga database lama bisa dipakai apa adanya.
// ---------------------------------------------------------------------------

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// User = akun web. Password disimpan sebagai bcrypt (kompatibel dengan hash Laravel $2y$).
type User struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name" gorm:"size:255;not null"`
	Email     string    `json:"email" gorm:"size:255;uniqueIndex;not null"`
	Password  string    `json:"-" gorm:"size:255;not null"`
	Role      string    `json:"role" gorm:"size:20;not null;default:user"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (User) TableName() string { return "users" }

// Device = ESP32 yang didaftarkan. DeviceCode harus sama persis dengan DEVICE_ID firmware
// (dipakai sebagai segmen topic MQTT).
type Device struct {
	ID         uint       `json:"id" gorm:"primaryKey"`
	UserID     uint       `json:"user_id" gorm:"index;not null"`
	DeviceCode string     `json:"device_code" gorm:"size:80;uniqueIndex;not null"`
	DeviceName string     `json:"device_name" gorm:"size:120;not null"`
	APIKeyHash string     `json:"-" gorm:"column:api_key_hash;size:64;not null"` // sisa skema lama; tidak dipakai
	Status     string     `json:"status" gorm:"size:20;not null;default:offline"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Device) TableName() string { return "devices" }

// InfusionSession = satu kali pemakaian infus pada satu perangkat. status: created | active | finished.
type InfusionSession struct {
	ID                uint       `json:"id" gorm:"primaryKey"`
	DeviceID          uint       `json:"device_id" gorm:"index;not null"`
	FluidName         string     `json:"fluid_name" gorm:"size:120;not null"`
	InitialWeightGram float64    `json:"initial_weight_gram" gorm:"type:decimal(10,2);not null"`
	TargetRateTPM     int        `json:"target_rate_tpm" gorm:"not null"`
	Status            string     `json:"status" gorm:"size:20;not null;default:created"`
	StartedAt         *time.Time `json:"started_at"`
	FinishedAt        *time.Time `json:"finished_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func (InfusionSession) TableName() string { return "infusion_sessions" }

// APIToken = token login browser (menggantikan Sanctum). Yang disimpan hanya hash SHA-256;
// token asli cuma dilihat browser sekali, saat login.
type APIToken struct {
	ID         uint       `gorm:"primaryKey"`
	UserID     uint       `gorm:"index;not null"`
	TokenHash  string     `gorm:"size:64;uniqueIndex;not null"`
	ExpiresAt  time.Time  `gorm:"index;not null"`
	LastUsedAt *time.Time
	CreatedAt  time.Time
}

func (APIToken) TableName() string { return "api_tokens" }
