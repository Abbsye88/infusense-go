package handler

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"infusense/backend-fiber/internal/auth"
	"infusense/backend-fiber/internal/model"
)

type userRef struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type deviceOut struct {
	model.Device
	User *userRef `json:"user,omitempty"`
}

// withOwners menempelkan {id, name} pemilik ke tiap perangkat (satu query untuk semuanya).
func (h *Handler) withOwners(rows []model.Device) []deviceOut {
	out := make([]deviceOut, 0, len(rows))
	ids := make([]uint, 0, len(rows))
	for _, d := range rows {
		ids = append(ids, d.UserID)
	}
	owners := map[uint]userRef{}
	if len(ids) > 0 {
		var us []model.User
		h.DB.Select("id", "name").Where("id IN ?", ids).Find(&us)
		for _, u := range us {
			owners[u.ID] = userRef{ID: u.ID, Name: u.Name}
		}
	}
	for _, d := range rows {
		o := deviceOut{Device: d}
		if r, ok := owners[d.UserID]; ok {
			rr := r
			o.User = &rr
		}
		out = append(out, o)
	}
	return out
}

// GET /api/devices?per_page=&page=
func (h *Handler) ListDevices(c fiber.Ctx) error {
	u := userOf(c)
	page, per := pageParams(c)
	var total int64
	if err := h.visibleDevices(u).Count(&total).Error; err != nil {
		return dbErr(c, err)
	}
	var rows []model.Device
	if err := h.visibleDevices(u).Order("created_at DESC, id DESC").Limit(per).Offset((page - 1) * per).Find(&rows).Error; err != nil {
		return dbErr(c, err)
	}
	return c.JSON(paginated(h.withOwners(rows), total, page, per))
}

// POST /api/devices
func (h *Handler) CreateDevice(c fiber.Ctx) error {
	u := userOf(c)
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()

	code, st := b.str("device_code")
	switch {
	case st == fBad:
		v.add("device_code", "Kode perangkat harus berupa teks.")
	case st == fAbsent:
		v.add("device_code", "Kode perangkat wajib diisi.")
	case tooLong(code, 80):
		v.add("device_code", "Kode perangkat maksimal 80 karakter.")
	case !deviceCodeRe.MatchString(code):
		v.add("device_code", "Kode perangkat hanya boleh huruf, angka, - dan _ (dipakai sebagai topic MQTT).")
	default:
		var n int64
		h.DB.Model(&model.Device{}).Where("device_code = ?", code).Count(&n)
		if n > 0 {
			v.add("device_code", "Kode perangkat sudah terdaftar.")
		}
	}
	name := reqString(v, b, "device_name", "Nama perangkat", 120)

	ownerID := u.ID
	if b.has("owner_id") {
		if _, ost := b.raw("owner_id"); ost { // null/kosong = tidak diisi
			n, kst := b.integer("owner_id")
			switch {
			case kst != fOK || n < 1:
				v.add("owner_id", "Pemilik tidak valid.")
			case !h.userExists(uint(n)):
				v.add("owner_id", "Pemilik tidak ditemukan.")
			case isAdmin(u): // hanya admin yang boleh mendaftarkan atas nama akun lain
				ownerID = uint(n)
			}
		}
	}
	if v.any() {
		return v.respond(c)
	}

	// Kolom api_key_hash warisan skema lama (NOT NULL); nilainya acak dan tidak dipakai untuk apa pun.
	junk := make([]byte, 24)
	if _, err := rand.Read(junk); err != nil {
		return dbErr(c, err)
	}
	d := model.Device{
		UserID: ownerID, DeviceCode: code, DeviceName: name,
		APIKeyHash: auth.HashToken(hex.EncodeToString(junk)), Status: "offline",
	}
	if err := h.DB.Create(&d).Error; err != nil {
		if isDuplicate(err) {
			v.add("device_code", "Kode perangkat sudah terdaftar.")
			return v.respond(c)
		}
		return dbErr(c, err)
	}
	return c.Status(201).JSON(fiber.Map{"device": d})
}

// GET /api/devices/:id (beserta sesinya)
func (h *Handler) ShowDevice(c fiber.Ctx) error {
	d := h.loadDevice(c)
	if d == nil {
		return nil
	}
	sessions := []model.InfusionSession{}
	h.DB.Where("device_id = ?", d.ID).Order("id").Find(&sessions)
	return c.JSON(struct {
		model.Device
		Sessions []model.InfusionSession `json:"sessions"`
	}{*d, sessions})
}

// PATCH /api/devices/:id : ganti nama (siapa pun yang boleh mengakses) atau pindah pemilik (admin).
func (h *Handler) UpdateDevice(c fiber.Ctx) error {
	d := h.loadDevice(c)
	if d == nil {
		return nil
	}
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()
	updates := map[string]any{}

	if b.has("device_name") {
		s, st := b.str("device_name")
		switch {
		case st != fOK:
			v.add("device_name", "Nama perangkat harus berupa teks.")
		case tooLong(s, 120):
			v.add("device_name", "Nama perangkat maksimal 120 karakter.")
		default:
			updates["device_name"] = s
		}
	}
	var newOwner uint
	if b.has("owner_id") {
		n, st := b.integer("owner_id")
		switch {
		case st != fOK || n < 1:
			v.add("owner_id", "Pemilik tidak valid.")
		case !h.userExists(uint(n)):
			v.add("owner_id", "Pemilik tidak ditemukan.")
		default:
			newOwner = uint(n)
		}
	}
	if v.any() {
		return v.respond(c)
	}
	if newOwner > 0 {
		if !isAdmin(userOf(c)) {
			return msg(c, 403, "Hanya admin yang boleh memindahkan pemilik perangkat.")
		}
		updates["user_id"] = newOwner
	}
	if len(updates) > 0 {
		if err := h.DB.Model(&model.Device{}).Where("id = ?", d.ID).Updates(updates).Error; err != nil {
			return dbErr(c, err)
		}
	}
	if err := h.DB.Take(d, d.ID).Error; err != nil {
		return dbErr(c, err)
	}
	return c.JSON(h.withOwners([]model.Device{*d})[0])
}

// DELETE /api/devices/:id : hanya pemilik atau admin. Sesinya ikut terhapus.
func (h *Handler) DeleteDevice(c fiber.Ctx) error {
	d := h.loadDevice(c)
	if d == nil {
		return nil
	}
	if !owns(userOf(c), d) {
		return msg(c, 403, "Hanya pemilik perangkat atau admin yang boleh menghapusnya.")
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("device_id = ?", d.ID).Delete(&model.InfusionSession{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Device{}, d.ID).Error
	})
	if err != nil {
		return dbErr(c, err)
	}
	return c.JSON(fiber.Map{"message": "Perangkat dihapus."})
}
