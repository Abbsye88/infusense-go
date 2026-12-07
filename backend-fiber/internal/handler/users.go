package handler

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"infusense/backend-fiber/internal/auth"
	"infusense/backend-fiber/internal/model"
)

// Manajemen akun: semua rute di sini dibungkus RequireAdmin (lihat routes.go).

type userOut struct {
	ID           uint      `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	DevicesCount int64     `json:"devices_count"`
	CreatedAt    time.Time `json:"created_at"`
}

func presentUser(u model.User, devices int64) userOut {
	return userOut{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, DevicesCount: devices, CreatedAt: u.CreatedAt}
}

func (h *Handler) deviceCount(userID uint) int64 {
	var n int64
	h.DB.Model(&model.Device{}).Where("user_id = ?", userID).Count(&n)
	return n
}

func (h *Handler) adminCount() int64 {
	var n int64
	h.DB.Model(&model.User{}).Where("role = ?", model.RoleAdmin).Count(&n)
	return n
}

func (h *Handler) userExists(id uint) bool {
	var n int64
	h.DB.Model(&model.User{}).Where("id = ?", id).Count(&n)
	return n > 0
}

// GET /api/users
func (h *Handler) ListUsers(c fiber.Ctx) error {
	var users []model.User
	if err := h.DB.Order("id").Find(&users).Error; err != nil {
		return dbErr(c, err)
	}
	type cnt struct {
		UserID uint
		Total  int64
	}
	var cs []cnt
	h.DB.Model(&model.Device{}).Select("user_id, COUNT(*) AS total").Group("user_id").Scan(&cs)
	counts := map[uint]int64{}
	for _, x := range cs {
		counts[x.UserID] = x.Total
	}
	out := make([]userOut, 0, len(users))
	for _, u := range users {
		out = append(out, presentUser(u, counts[u.ID]))
	}
	return c.JSON(out)
}

// optionalRole membaca "role" (boleh tidak dikirim). ok=false bila isinya tidak valid.
func optionalRole(v *vErrors, b body) (role string, given bool) {
	if !b.has("role") {
		return "", false
	}
	s, st := b.str("role")
	if st != fOK || (s != model.RoleAdmin && s != model.RoleUser) {
		v.add("role", "Peran harus admin atau user.")
		return "", false
	}
	return s, true
}

// POST /api/users
func (h *Handler) CreateUser(c fiber.Ctx) error {
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()
	name := reqString(v, b, "name", "Nama", 120)
	email := reqEmail(v, b)
	password := reqPassword(v, b, "password")
	role, given := optionalRole(v, b)
	if !given {
		role = model.RoleUser
	}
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
	u := model.User{Name: name, Email: email, Password: hash, Role: role}
	if err := h.DB.Create(&u).Error; err != nil {
		if isDuplicate(err) {
			v.add("email", "Email sudah terdaftar.")
			return v.respond(c)
		}
		return dbErr(c, err)
	}
	return c.Status(201).JSON(presentUser(u, 0))
}

// PATCH /api/users/:id : nama, peran, atau password.
func (h *Handler) UpdateUser(c fiber.Ctx) error {
	id, ok := idParam(c, "id")
	var u model.User
	if !ok || h.DB.Take(&u, id).Error != nil {
		return msg(c, 404, "Akun tidak ditemukan.")
	}
	b, ok := parseBody(c)
	if !ok {
		return badJSON(c)
	}
	v := newV()
	updates := map[string]any{}

	if b.has("name") {
		s, st := b.str("name")
		switch {
		case st != fOK:
			v.add("name", "Nama harus berupa teks.")
		case tooLong(s, 120):
			v.add("name", "Nama maksimal 120 karakter.")
		default:
			updates["name"] = s
		}
	}
	role, roleGiven := optionalRole(v, b)
	newPassword := ""
	if b.has("password") {
		s, st := b.strRaw("password")
		switch {
		case st != fOK:
			v.add("password", "Password harus berupa teks.")
		case passwordProblem(s) != "":
			v.add("password", passwordProblem(s))
		default:
			newPassword = s
		}
	}
	if v.any() {
		return v.respond(c)
	}

	if roleGiven && role != model.RoleAdmin && u.Role == model.RoleAdmin && h.adminCount() <= 1 {
		return msg(c, 422, "Tidak bisa menurunkan admin terakhir.")
	}
	if roleGiven {
		updates["role"] = role
	}
	if newPassword != "" {
		hash, err := auth.HashPassword(newPassword)
		if err != nil {
			return dbErr(c, err)
		}
		updates["password"] = hash
	}
	if len(updates) > 0 {
		if err := h.DB.Model(&model.User{}).Where("id = ?", u.ID).Updates(updates).Error; err != nil {
			return dbErr(c, err)
		}
	}
	// Password diganti: semua sesi login lama akun itu dicabut.
	if newPassword != "" {
		h.DB.Where("user_id = ?", u.ID).Delete(&model.APIToken{})
	}
	if err := h.DB.Take(&u, u.ID).Error; err != nil {
		return dbErr(c, err)
	}
	return c.JSON(presentUser(u, h.deviceCount(u.ID)))
}

// DELETE /api/users/:id
func (h *Handler) DeleteUser(c fiber.Ctx) error {
	id, ok := idParam(c, "id")
	var u model.User
	if !ok || h.DB.Take(&u, id).Error != nil {
		return msg(c, 404, "Akun tidak ditemukan.")
	}
	if u.ID == userOf(c).ID {
		return msg(c, 422, "Kamu tidak bisa menghapus akunmu sendiri.")
	}
	if h.deviceCount(u.ID) > 0 {
		return msg(c, 422, "Akun ini masih memiliki perangkat. Pindahkan pemiliknya (menu Perangkat) atau hapus perangkatnya dulu.")
	}
	h.DB.Where("user_id = ?", u.ID).Delete(&model.APIToken{})
	if err := h.DB.Delete(&model.User{}, u.ID).Error; err != nil {
		return dbErr(c, err)
	}
	return c.JSON(fiber.Map{"message": "Akun dihapus."})
}
