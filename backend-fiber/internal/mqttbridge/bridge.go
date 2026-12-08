// Package mqttbridge menghubungkan Fiber ke broker MQTT tempat ESP32 berbicara:
//
//	ESP32 --publish--> <prefix>/<kode>/telemetry --> Fiber --> cache live + tabel sensor_readings
//	browser --> API Go (POST /api/devices/:id/commands) --publish--> <prefix>/<kode>/command --> ESP32
package mqttbridge

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"gorm.io/gorm"

	"infusense/backend-fiber/internal/model"
	"infusense/backend-fiber/internal/telemetry"
)

const (
	maxTrackedDevices = 1000            // batas cache supaya kode perangkat asing tidak menumpuk memori
	lookupTTL         = 3 * time.Second // seberapa sering status terdaftar/sesi aktif dicek ulang ke DB
)

type Config struct {
	URL        string // mis. ssl://host:8883 atau tcp://host:1883
	Username   string
	Password   string
	Prefix     string        // default "infusense"
	StoreEvery time.Duration // jeda minimal simpan ke DB per perangkat (firmware kirim tiap 400 ms)
}

type flags struct {
	alarm, overload, auto bool
	status                string
}

type deviceState struct {
	registered bool
	sessionID  uint
	checkedAt  time.Time

	live       model.SensorReading
	seen       time.Time
	hasLive    bool
	lastStored time.Time
	lastFlags  flags
}

type Bridge struct {
	cfg    Config
	db     *gorm.DB
	client mqtt.Client

	mu      sync.Mutex
	devices map[string]*deviceState
}

func New(db *gorm.DB, cfg Config) *Bridge {
	if cfg.Prefix == "" {
		cfg.Prefix = "infusense"
	}
	if cfg.StoreEvery <= 0 {
		cfg.StoreEvery = 5 * time.Second
	}
	return &Bridge{cfg: cfg, db: db, devices: map[string]*deviceState{}}
}

// Start tidak memblokir: koneksi awal di-retry di background supaya Fiber tetap
// naik walau broker sedang tidak terjangkau.
func (b *Bridge) Start() error {
	if b.cfg.URL == "" {
		return errors.New("MQTT_URL kosong")
	}
	opts := mqtt.NewClientOptions().
		AddBroker(b.cfg.URL).
		SetClientID(fmt.Sprintf("infuseshub-fiber-%d", time.Now().UnixNano()%1000000)).
		SetCleanSession(true).
		SetKeepAlive(30 * time.Second).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5 * time.Second)
	if b.cfg.Username != "" {
		opts.SetUsername(b.cfg.Username).SetPassword(b.cfg.Password)
	}
	topic := b.cfg.Prefix + "/+/telemetry"
	// Subscribe di OnConnect supaya diulang otomatis setelah reconnect.
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		t := c.Subscribe(topic, 0, b.onTelemetry)
		if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			log.Printf("[mqtt] subscribe %s gagal: %v", topic, t.Error())
			return
		}
		log.Printf("[mqtt] terhubung, subscribe %s", topic)
	})
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		log.Printf("[mqtt] koneksi putus: %v (auto-reconnect aktif)", err)
	})
	b.client = mqtt.NewClient(opts)
	b.client.Connect() // tidak memblokir karena ConnectRetry=true
	return nil
}

// refresh memperbarui status terdaftar + sesi aktif (maks 1x per lookupTTL).
// Dipanggil dengan b.mu terkunci.
func (b *Bridge) refresh(code string, st *deviceState, now time.Time) {
	if !st.checkedAt.IsZero() && now.Sub(st.checkedAt) < lookupTTL {
		return
	}
	st.checkedAt = now
	var dev struct{ ID uint }
	err := b.db.Table("devices").Select("id").Where("device_code = ?", code).Take(&dev).Error
	st.registered = err == nil
	st.sessionID = 0
	if !st.registered {
		return
	}
	var sid uint
	b.db.Table("infusion_sessions").
		Where("device_id = ? AND status = ?", dev.ID, "active").
		Order("id DESC").Limit(1).Select("id").Scan(&sid)
	st.sessionID = sid
}

func (b *Bridge) onTelemetry(_ mqtt.Client, m mqtt.Message) {
	code, ok := telemetry.DeviceFromTopic(b.cfg.Prefix, m.Topic())
	if !ok {
		return
	}
	now := time.Now()
	r, err := telemetry.MapTelemetry(code, 0, m.Payload(), now)
	if err != nil {
		log.Printf("[mqtt] %s: payload ditolak: %v", code, err)
		return
	}

	b.mu.Lock()
	st, known := b.devices[code]
	if !known {
		if len(b.devices) >= maxTrackedDevices {
			b.mu.Unlock()
			return
		}
		st = &deviceState{}
		b.devices[code] = st
	}
	b.refresh(code, st, now)
	// CATATAN: "terdaftar" BUKAN autentikasi. Siapa pun yang bisa publish ke broker
	// bisa memalsukan telemetri; keamanan sebenarnya ada di auth + ACL broker.
	if !st.registered {
		b.mu.Unlock()
		if !known {
			log.Printf("[mqtt] perangkat %q belum terdaftar di web, data diabaikan", code)
		}
		return
	}
	r.SessionID = st.sessionID
	st.live, st.seen, st.hasLive = r, now, true

	f := flags{r.AlarmEmpty, r.Overload, r.AutoMode, r.StatusText}
	store := r.SessionID > 0 && (st.lastStored.IsZero() || st.lastFlags != f || now.Sub(st.lastStored) >= b.cfg.StoreEvery)
	if store {
		st.lastStored, st.lastFlags = now, f
	}
	b.mu.Unlock()

	if store {
		if err := b.db.Create(&r).Error; err != nil {
			log.Printf("[mqtt] %s: gagal simpan: %v", code, err)
		}
	}
}

// Latest mengembalikan telemetri terakhir dari memori (diisi tiap ~400 ms oleh
// perangkat) beserta waktu diterimanya. Memenuhi handler.LiveSource.
func (b *Bridge) Latest(code string) (model.SensorReading, time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, ok := b.devices[code]
	if !ok || !st.hasLive {
		return model.SensorReading{}, time.Time{}, false
	}
	return st.live, st.seen, true
}

// PublishCommand memenuhi handler.CommandPublisher.
func (b *Bridge) PublishCommand(deviceCode string, payload []byte) error {
	if !telemetry.ValidDeviceCode(deviceCode) {
		return errors.New("kode perangkat tidak valid")
	}
	if b.client == nil || !b.client.IsConnectionOpen() {
		return errors.New("tidak terhubung ke broker MQTT")
	}
	t := b.client.Publish(b.cfg.Prefix+"/"+deviceCode+"/command", 1, false, payload)
	if !t.WaitTimeout(5 * time.Second) {
		return errors.New("timeout publish ke broker MQTT")
	}
	return t.Error()
}
