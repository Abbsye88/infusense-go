package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"infusense/backend-fiber/internal/handler"
	"infusense/backend-fiber/internal/model"
	"infusense/backend-fiber/internal/mqttbridge"
)

func envBool(key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && n > 0 {
		return n
	}
	return def
}

func main() {
	_ = godotenv.Load()

	// loc=UTC: semua waktu disimpan UTC (sama dengan kebiasaan Laravel) dan dikirim ke browser
	// dengan akhiran "Z", jadi tampilan jam mengikuti zona waktu browser.
	dsn := os.Getenv("DB_USER") + ":" + os.Getenv("DB_PASSWORD") +
		"@tcp(" + os.Getenv("DB_HOST") + ":" + os.Getenv("DB_PORT") + ")/" +
		os.Getenv("DB_NAME") + "?charset=utf8mb4&parseTime=True&loc=UTC"

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
		Logger: logger.New(log.New(os.Stdout, "", log.LstdFlags), logger.Config{
			SlowThreshold: 500 * time.Millisecond, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		log.Fatal("koneksi database gagal: ", err)
	}
	if err := ensureSchema(db); err != nil {
		log.Fatal("migrasi database gagal: ", err)
	}

	// Perintah administrasi: `go run ./cmd/api create-user ...` dan `make-admin ...`
	if len(os.Args) > 1 {
		runCLI(db, os.Args[1], os.Args[2:])
		return
	}

	// Jembatan MQTT <-> ESP32 (aktif bila MQTT_URL diisi).
	var publisher handler.CommandPublisher
	var live handler.LiveSource
	if url := os.Getenv("MQTT_URL"); url != "" {
		bridge := mqttbridge.New(db, mqttbridge.Config{
			URL: url, Username: os.Getenv("MQTT_USERNAME"), Password: os.Getenv("MQTT_PASSWORD"),
			Prefix: os.Getenv("MQTT_TOPIC_PREFIX"), StoreEvery: time.Duration(envInt("MQTT_STORE_EVERY_SEC", 0)) * time.Second,
		})
		if err := bridge.Start(); err != nil {
			log.Println("MQTT tidak aktif: ", err)
		} else {
			publisher, live = bridge, bridge
		}
	} else {
		log.Println("MQTT_URL kosong: telemetri dari ESP32 tidak akan diterima")
	}

	cfg := handler.Config{
		RegistrationOpen: envBool("ALLOW_REGISTRATION", false),
		TokenTTL:         time.Duration(envInt("TOKEN_TTL_DAYS", 7)) * 24 * time.Hour,
	}
	h := handler.New(db, publisher, live, cfg)

	app := fiber.New()
	app.Get("/api/status", func(c fiber.Ctx) error {
		// "mqtt": true hanya berarti jembatan sudah dibuat; kepastian tersambung ada di log
		// "[mqtt] terhubung".
		return c.JSON(fiber.Map{"service": "infuseshub", "status": "ok", "mqtt": publisher != nil})
	})
	h.Routes(app)

	if dir := os.Getenv("FRONTEND_DIR"); dir != "" {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			log.Println("FRONTEND_DIR tidak ditemukan, web tidak disajikan dari Go: ", dir)
		} else {
			handler.ServeFrontend(app, dir)
			log.Println("menyajikan web dari ", dir)
		}
	}

	host := os.Getenv("APP_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8000"
	}
	log.Printf("InfusesHub berjalan di http://%s:%s (pendaftaran terbuka: %v)", host, port, cfg.RegistrationOpen)
	log.Fatal(app.Listen(host + ":" + port))
}

// ensureSchema menyiapkan tabel. Tabel lama buatan Laravel (users, devices, infusion_sessions)
// dibiarkan apa adanya; hanya kolom `role` yang ditambahkan bila belum ada.
func ensureSchema(db *gorm.DB) error {
	m := db.Migrator()

	for _, t := range []any{&model.User{}, &model.Device{}, &model.InfusionSession{}, &model.APIToken{}} {
		if !m.HasTable(t) {
			if err := m.CreateTable(t); err != nil {
				return err
			}
		}
	}

	if !m.HasColumn(&model.User{}, "role") {
		if err := m.AddColumn(&model.User{}, "Role"); err != nil {
			return err
		}
		// Supaya tidak ada sistem tanpa admin: bila belum ada admin, akun TERTUA dijadikan admin.
		var admins int64
		db.Model(&model.User{}).Where("role = ?", model.RoleAdmin).Count(&admins)
		if admins == 0 {
			var first model.User
			if db.Order("id").Take(&first).Error == nil {
				db.Model(&model.User{}).Where("id = ?", first.ID).Update("role", model.RoleAdmin)
			}
		}
	}

	// Tabel telemetri/perintah: AutoMigrate (hanya menambah, tidak menghapus).
	return db.AutoMigrate(&model.SensorReading{}, &model.ControlCommand{}, &model.Alert{})
}
