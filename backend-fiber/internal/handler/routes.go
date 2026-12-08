package handler

import (
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// Routes memasang semua rute API. Rute publik didaftarkan SEBELUM grup yang memakai Auth.
func (h *Handler) Routes(app *fiber.App) {
	app.Get("/api/registration", h.RegistrationStatus)
	app.Post("/api/register", h.throttle(h.authLimit, ipKey), h.Register)
	app.Post("/api/login", h.throttle(h.authLimit, ipKey), h.Login)

	api := app.Group("/api", h.Auth)
	api.Post("/logout", h.Logout)
	api.Get("/user", h.Me)

	api.Get("/devices", h.ListDevices)
	api.Post("/devices", h.CreateDevice)
	api.Get("/devices/:id", h.ShowDevice)
	api.Patch("/devices/:id", h.UpdateDevice)
	api.Delete("/devices/:id", h.DeleteDevice)
	api.Get("/devices/:id/latest", h.Latest)
	api.Get("/devices/:id/commands", h.Commands)
	api.Post("/devices/:id/commands", h.throttle(h.cmdLimit, userKeyFn), h.SendCommand)

	api.Get("/sessions", h.ListSessions)
	api.Post("/sessions", h.CreateSession)
	api.Get("/sessions/:id", h.ShowSession)
	api.Patch("/sessions/:id/start", h.StartSession)
	api.Patch("/sessions/:id/finish", h.FinishSession)
	api.Get("/sessions/:id/readings", h.Readings)
	api.Get("/sessions/:id/statistics", h.Statistics)

	// Manajemen akun: hanya admin.
	api.Get("/users", h.RequireAdmin, h.ListUsers)
	api.Post("/users", h.RequireAdmin, h.CreateUser)
	api.Patch("/users/:id", h.RequireAdmin, h.UpdateUser)
	api.Delete("/users/:id", h.RequireAdmin, h.DeleteUser)
}

// ServeFrontend menyajikan hasil `npm run build` (folder dist) dari server Go yang sama,
// dengan fallback ke index.html untuk rute React Router. Panggil SETELAH Routes.
func ServeFrontend(app *fiber.App, dir string) {
	root, err := filepath.Abs(dir)
	if err != nil {
		root = dir
	}
	app.Use(func(c fiber.Ctx) error {
		p := c.Path()
		if strings.HasPrefix(p, "/api") {
			return c.Next()
		}
		if m := c.Method(); m != "GET" && m != "HEAD" {
			return c.Next()
		}
		file := filepath.Join(root, filepath.FromSlash(path.Clean("/"+p)))
		if st, err := os.Stat(file); err != nil || st.IsDir() {
			file = filepath.Join(root, "index.html")
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return c.Next()
		}
		if ct := mime.TypeByExtension(filepath.Ext(file)); ct != "" {
			c.Set("Content-Type", ct)
		}
		return c.Send(data)
	})
}
