package handler

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"infusense/backend-fiber/internal/auth"
	"infusense/backend-fiber/internal/model"
)

// GET /api/registration: dipakai halaman login untuk menyembunyikan tombol daftar.
func (h *Handler) RegistrationStatus(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"open": h.Cfg.RegistrationOpen})
}

func (h *Handler) issueToken(userID uint) (string, error) {
	plain, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	h.DB.Where("expires_at < ?", now).Delete(&model.APIToken{}) // bersih-bersih token kedaluwarsa
	t := model.APIToken{UserID: userID, TokenHash: hash, ExpiresAt: now.Add(h.Cfg.TokenTTL)}
	if err := h.DB.Create(&t).Error; err != nil {
		return "", err
	}
	return plain, nil
}

func (h *Handler) emailTaken(email string, exceptID uint) bool {
	var n int64
	q := h.DB.Model(&model.User{}).Where("email = ?", email)
	if exceptID > 0 {
		q = q.Where("id <> ?", exceptID)
	}
	q.Count(&n)
	return n > 0
}

func isDuplicate(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate")
}

// POST /api/register. Peran selalu "user"; admin hanya dibuat admin lain atau lewat CLI.
func (h *Handler) Register(c fiber.Ctx) error {
	if !h.Cfg.RegistrationOpen {
		return msg(c, 403, "Pendaftaran ditutup.")
	}
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()
	name := reqString(v, b, "name", "Nama", 120)
	email := reqEmail(v, b)
	password := reqPassword(v, b, "password")
	if email != "" && h.emailTaken(email, 0) {
		v.add("email", "Email sudah terdaftar.")
	}
	if v.any() {
		return v.respond(c)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return dbErr(c, err)
	}
	u := model.User{Name: name, Email: email, Password: hash, Role: model.RoleUser}
	if err := h.DB.Create(&u).Error; err != nil {
		if isDuplicate(err) {
			v.add("email", "Email sudah terdaftar.")
			return v.respond(c)
		}
		return dbErr(c, err)
	}
	token, err := h.issueToken(u.ID)
	if err != nil {
		return dbErr(c, err)
	}
	return c.Status(201).JSON(fiber.Map{"user": u, "token": token})
}

// POST /api/login
func (h *Handler) Login(c fiber.Ctx) error {
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()
	email := reqEmail(v, b)
	// Saat login aturan panjang password tidak relevan: cukup wajib diisi.
	password, pst := b.strRaw("password")
	if pst != fOK {
		v.add("password", "Password wajib diisi.")
	}
	if v.any() {
		return v.respond(c)
	}
	var u model.User
	err := h.DB.Where("email = ?", email).Take(&u).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return dbErr(c, err)
	}
	if err != nil || !auth.CheckPassword(u.Password, password) {
		return c.Status(422).JSON(fiber.Map{
			"message": "Email atau password salah.",
			"errors":  fiber.Map{"email": []string{"Email atau password salah."}},
		})
	}
	token, err := h.issueToken(u.ID)
	if err != nil {
		return dbErr(c, err)
	}
	return c.JSON(fiber.Map{"user": u, "token": token})
}

// POST /api/logout: mencabut token yang sedang dipakai.
func (h *Handler) Logout(c fiber.Ctx) error {
	if id, ok := c.Locals(tokenKey).(uint); ok {
		h.DB.Delete(&model.APIToken{}, id)
	}
	return c.JSON(fiber.Map{"message": "Berhasil logout."})
}

// GET /api/user
func (h *Handler) Me(c fiber.Ctx) error {
	return c.JSON(userOf(c))
}
