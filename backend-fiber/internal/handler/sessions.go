package handler

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"infusense/backend-fiber/internal/model"
)

type deviceRef struct {
	ID         uint   `json:"id"`
	DeviceCode string `json:"device_code"`
	DeviceName string `json:"device_name"`
}

type sessionOut struct {
	model.InfusionSession
	Device *deviceRef `json:"device,omitempty"`
}

func (h *Handler) visibleSessions(u *model.User) *gorm.DB {
	return h.DB.Model(&model.InfusionSession{}).
		Where("device_id IN (?)", h.visibleDevices(u).Select("id"))
}

// GET /api/sessions?per_page=&page=
func (h *Handler) ListSessions(c fiber.Ctx) error {
	u := userOf(c)
	page, per := pageParams(c)
	var total int64
	if err := h.visibleSessions(u).Count(&total).Error; err != nil {
		return dbErr(c, err)
	}
	var rows []model.InfusionSession
	if err := h.visibleSessions(u).Order("created_at DESC, id DESC").Limit(per).Offset((page - 1) * per).Find(&rows).Error; err != nil {
		return dbErr(c, err)
	}

	refs := map[uint]deviceRef{}
	ids := make([]uint, 0, len(rows))
	for _, s := range rows {
		ids = append(ids, s.DeviceID)
	}
	if len(ids) > 0 {
		var ds []model.Device
		h.DB.Select("id", "device_code", "device_name").Where("id IN ?", ids).Find(&ds)
		for _, d := range ds {
			refs[d.ID] = deviceRef{ID: d.ID, DeviceCode: d.DeviceCode, DeviceName: d.DeviceName}
		}
	}
	out := make([]sessionOut, 0, len(rows))
	for _, s := range rows {
		o := sessionOut{InfusionSession: s}
		if r, ok := refs[s.DeviceID]; ok {
			rr := r
			o.Device = &rr
		}
		out = append(out, o)
	}
	return c.JSON(paginated(out, total, page, per))
}

// POST /api/sessions
func (h *Handler) CreateSession(c fiber.Ctx) error {
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()

	var deviceID uint
	if n, st := b.integer("device_id"); st != fOK || n < 1 {
		v.add("device_id", "Perangkat wajib dipilih.")
	} else {
		deviceID = uint(n)
	}
	fluid := reqString(v, b, "fluid_name", "Nama cairan", 120)

	weight, wst := b.num("initial_weight_gram")
	switch {
	case wst != fOK:
		v.add("initial_weight_gram", "Berat awal wajib diisi dengan angka.")
	case weight < 0:
		v.add("initial_weight_gram", "Berat awal tidak boleh negatif.")
	case weight > 99999999:
		v.add("initial_weight_gram", "Berat awal terlalu besar.")
	}
	tpm, tst := b.integer("target_rate_tpm")
	switch {
	case tst != fOK:
		v.add("target_rate_tpm", "Target TPM wajib diisi dengan bilangan bulat.")
	case tpm < 1 || tpm > 300:
		v.add("target_rate_tpm", "Target TPM harus antara 1 dan 300.")
	}

	var d model.Device
	if deviceID > 0 {
		if h.DB.Take(&d, deviceID).Error != nil {
			v.add("device_id", "Perangkat tidak ditemukan.")
		}
	}
	if v.any() {
		return v.respond(c)
	}
	// Ada tetapi bukan milik/bersama akun ini: pura-pura tidak ada.
	if !h.canAccess(userOf(c), &d) {
		return msg(c, 404, "Perangkat tidak ditemukan.")
	}

	s := model.InfusionSession{
		DeviceID: d.ID, FluidName: fluid, InitialWeightGram: weight, TargetRateTPM: tpm, Status: "created",
	}
	if err := h.DB.Create(&s).Error; err != nil {
		return dbErr(c, err)
	}
	return c.Status(201).JSON(s)
}

// GET /api/sessions/:id (beserta perangkatnya)
func (h *Handler) ShowSession(c fiber.Ctx) error {
	s, d := h.loadSession(c)
	if s == nil {
		return nil
	}
	return c.JSON(struct {
		model.InfusionSession
		Device model.Device `json:"device"`
	}{*s, *d})
}

// PATCH /api/sessions/:id/start
func (h *Handler) StartSession(c fiber.Ctx) error {
	s, d := h.loadSession(c)
	if s == nil {
		return nil
	}
	if s.Status == "finished" {
		return msg(c, 422, "Sesi sudah selesai.")
	}
	var other int64
	h.DB.Model(&model.InfusionSession{}).
		Where("device_id = ? AND status = ? AND id <> ?", d.ID, "active", s.ID).Count(&other)
	if other > 0 {
		return msg(c, 422, "Sudah ada sesi aktif untuk perangkat ini. Selesaikan dulu sesi tersebut.")
	}
	now := time.Now().UTC()
	if err := h.DB.Model(&model.InfusionSession{}).Where("id = ?", s.ID).
		Updates(map[string]any{"status": "active", "started_at": now}).Error; err != nil {
		return dbErr(c, err)
	}
	h.DB.Take(s, s.ID)
	return c.JSON(s)
}

// PATCH /api/sessions/:id/finish
func (h *Handler) FinishSession(c fiber.Ctx) error {
	s, _ := h.loadSession(c)
	if s == nil {
		return nil
	}
	now := time.Now().UTC()
	if err := h.DB.Model(&model.InfusionSession{}).Where("id = ?", s.ID).
		Updates(map[string]any{"status": "finished", "finished_at": now}).Error; err != nil {
		return dbErr(c, err)
	}
	h.DB.Take(s, s.ID)
	return c.JSON(s)
}
