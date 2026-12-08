// Package handler = seluruh API web InfusesHub (login, akun, perangkat, sesi, telemetri, kendali).
// Dulu terbagi dua (Laravel untuk web, Fiber untuk MQTT); sekarang satu server Go.
package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"infusense/backend-fiber/internal/auth"
	"infusense/backend-fiber/internal/model"
)

// OnlineWindow: perangkat dianggap online bila telemetri terakhir lebih baru dari ini.
// Firmware mengirim tiap 400 ms, jadi 10 detik sudah sangat longgar.
const OnlineWindow = 10 * time.Second

const (
	userKey  = "auth.user"
	tokenKey = "auth.token"
)

// CommandPublisher mengirim perintah ke perangkat (diimplementasikan mqttbridge.Bridge).
type CommandPublisher interface {
	PublishCommand(deviceCode string, payload []byte) error
}

// LiveSource memberi telemetri terakhir dari memori (diimplementasikan mqttbridge.Bridge).
type LiveSource interface {
	Latest(code string) (model.SensorReading, time.Time, bool)
}

type Config struct {
	RegistrationOpen bool          // ALLOW_REGISTRATION
	TokenTTL         time.Duration // masa berlaku token login
}

type Handler struct {
	DB   *gorm.DB
	Cmd  CommandPublisher // nil bila MQTT tidak dikonfigurasi
	Live LiveSource       // nil bila MQTT tidak dikonfigurasi
	Cfg  Config

	authLimit *limiter // login/register: 10 per menit per IP
	cmdLimit  *limiter // perintah ke perangkat: 30 per menit per akun
}

func New(db *gorm.DB, cmd CommandPublisher, live LiveSource, cfg Config) *Handler {
	if cfg.TokenTTL <= 0 {
		cfg.TokenTTL = 7 * 24 * time.Hour
	}
	return &Handler{
		DB: db, Cmd: cmd, Live: live, Cfg: cfg,
		authLimit: newLimiter(10, time.Minute),
		cmdLimit:  newLimiter(30, time.Minute),
	}
}

// ---------------------------------------------------------------------------
// Respons umum
// ---------------------------------------------------------------------------

func msg(c fiber.Ctx, status int, m string) error {
	return c.Status(status).JSON(fiber.Map{"message": m})
}

func unauthenticated(c fiber.Ctx) error {
	return msg(c, 401, "Sesi login tidak valid atau sudah habis. Silakan login ulang.")
}

func badJSON(c fiber.Ctx) error {
	return msg(c, 400, "Isi permintaan harus berupa JSON object.")
}

func dbErr(c fiber.Ctx, err error) error {
	_ = err // detail error tidak dibocorkan ke browser
	return msg(c, 500, "Terjadi kesalahan di server.")
}

func userOf(c fiber.Ctx) *model.User {
	u, _ := c.Locals(userKey).(*model.User)
	return u
}

func idParam(c fiber.Ctx, name string) (uint, bool) {
	n, err := strconv.ParseUint(c.Params(name), 10, 32)
	if err != nil || n == 0 {
		return 0, false
	}
	return uint(n), true
}

func isAdmin(u *model.User) bool { return u != nil && u.Role == model.RoleAdmin }

// ---------------------------------------------------------------------------
// Pagination (bentuk JSON sama dengan paginate() Laravel: data, total, current_page, ...)
// ---------------------------------------------------------------------------

func pageParams(c fiber.Ctx) (page, per int) {
	page, per = 1, 10
	if s := c.Query("page"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 1 {
			page = n
		}
	}
	if s := c.Query("per_page"); s != "" {
		n, _ := strconv.Atoi(s)
		per = n
	}
	if per < 1 {
		per = 1
	}
	if per > 100 {
		per = 100
	}
	return page, per
}

func paginated(items any, total int64, page, per int) fiber.Map {
	last := int((total + int64(per) - 1) / int64(per))
	if last < 1 {
		last = 1
	}
	var from, to any
	offset := (page - 1) * per
	if total > 0 && int64(offset) < total {
		from = offset + 1
		end := int64(offset + per)
		if end > total {
			end = total
		}
		to = end
	}
	return fiber.Map{
		"current_page": page, "data": items, "per_page": per, "total": total,
		"last_page": last, "from": from, "to": to,
	}
}

// ---------------------------------------------------------------------------
// Autentikasi & otorisasi
// ---------------------------------------------------------------------------

// Auth memeriksa token Bearer dan menaruh akunnya di c.Locals.
func (h *Handler) Auth(c fiber.Ctx) error {
	hdr := c.Get("Authorization")
	if len(hdr) < 8 || !strings.EqualFold(hdr[:7], "Bearer ") {
		return unauthenticated(c)
	}
	plain := strings.TrimSpace(hdr[7:])
	if plain == "" {
		return unauthenticated(c)
	}
	var tok model.APIToken
	if err := h.DB.Where("token_hash = ? AND expires_at > ?", auth.HashToken(plain), time.Now().UTC()).Take(&tok).Error; err != nil {
		return unauthenticated(c)
	}
	var u model.User
	if err := h.DB.Take(&u, tok.UserID).Error; err != nil {
		return unauthenticated(c)
	}
	// Catat pemakaian paling sering tiap 5 menit (dashboard memanggil API terus-menerus).
	if tok.LastUsedAt == nil || time.Since(*tok.LastUsedAt) > 5*time.Minute {
		h.DB.Model(&model.APIToken{}).Where("id = ?", tok.ID).Update("last_used_at", time.Now().UTC())
	}
	c.Locals(userKey, &u)
	c.Locals(tokenKey, tok.ID)
	return c.Next()
}

// RequireAdmin dipasang setelah Auth pada rute khusus admin.
func (h *Handler) RequireAdmin(c fiber.Ctx) error {
	if !isAdmin(userOf(c)) {
		return msg(c, 403, "Hanya admin yang boleh melakukan ini.")
	}
	return c.Next()
}

// visibleDevices: admin melihat semua perangkat. Akun biasa melihat perangkat miliknya sendiri DAN
// perangkat milik admin (perangkat bersama); perangkat akun biasa lain tidak terlihat.
func (h *Handler) visibleDevices(u *model.User) *gorm.DB {
	q := h.DB.Model(&model.Device{})
	if isAdmin(u) {
		return q
	}
	admins := h.DB.Model(&model.User{}).Select("id").Where("role = ?", model.RoleAdmin)
	return q.Where("user_id = ? OR user_id IN (?)", u.ID, admins)
}

// owns: pemilik sebenarnya atau admin (untuk tindakan berat seperti menghapus perangkat).
func owns(u *model.User, d *model.Device) bool {
	return isAdmin(u) || d.UserID == u.ID
}

// canAccess: boleh melihat, memantau, mengendalikan, dan mengedit (nama, sesi, kalibrasi).
func (h *Handler) canAccess(u *model.User, d *model.Device) bool {
	if owns(u, d) {
		return true
	}
	var n int64
	h.DB.Model(&model.User{}).Where("id = ? AND role = ?", d.UserID, model.RoleAdmin).Count(&n)
	return n > 0
}

// loadDevice membaca :id dari URL dan memastikan akun ini boleh mengaksesnya.
// Bila tidak, 404 sudah dikirim dan hasilnya nil (pemanggil cukup `return nil`).
func (h *Handler) loadDevice(c fiber.Ctx) *model.Device {
	id, ok := idParam(c, "id")
	var d model.Device
	if !ok || h.DB.Take(&d, id).Error != nil || !h.canAccess(userOf(c), &d) {
		_ = msg(c, 404, "Perangkat tidak ditemukan.")
		return nil
	}
	return &d
}

// loadSession seperti loadDevice, untuk sesi infus (lewat perangkatnya).
func (h *Handler) loadSession(c fiber.Ctx) (*model.InfusionSession, *model.Device) {
	id, ok := idParam(c, "id")
	var s model.InfusionSession
	var d model.Device
	if !ok || h.DB.Take(&s, id).Error != nil || h.DB.Take(&d, s.DeviceID).Error != nil || !h.canAccess(userOf(c), &d) {
		_ = msg(c, 404, "Sesi tidak ditemukan.")
		return nil, nil
	}
	return &s, &d
}

func (h *Handler) activeSessionID(deviceID uint) uint {
	var sid uint
	h.DB.Model(&model.InfusionSession{}).
		Where("device_id = ? AND status = ?", deviceID, "active").
		Order("id DESC").Limit(1).Select("id").Scan(&sid)
	return sid
}

// ---------------------------------------------------------------------------
// Pembatas laju (pengganti throttle Laravel)
// ---------------------------------------------------------------------------

func (h *Handler) throttle(l *limiter, key func(c fiber.Ctx) string) func(c fiber.Ctx) error {
	return func(c fiber.Ctx) error {
		ok, retry := l.allow(key(c))
		if !ok {
			c.Set("Retry-After", strconv.Itoa(retry))
			return msg(c, 429, "Terlalu banyak permintaan. Coba lagi dalam beberapa detik.")
		}
		return c.Next()
	}
}

func ipKey(c fiber.Ctx) string { return "ip:" + c.IP() }

func userKeyFn(c fiber.Ctx) string {
	if u := userOf(c); u != nil {
		return "u:" + strconv.FormatUint(uint64(u.ID), 10)
	}
	return ipKey(c)
}
