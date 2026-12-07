package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"gorm.io/gorm"

	"infusense/backend-fiber/internal/auth"
	"infusense/backend-fiber/internal/handler"
	"infusense/backend-fiber/internal/model"
)

// Pengganti `php artisan app:create-user` dan `app:make-admin`.
//
//	go run ./cmd/api create-user kamu@email.com --name="Nama" --admin
//	go run ./cmd/api make-admin kamu@email.com

const usage = `Perintah:
  (tanpa argumen)                         jalankan server
  create-user <email> [--name=Nama] [--admin]   buat akun (password diminta lewat prompt)
  make-admin  <email>                     jadikan akun yang sudah ada sebagai admin`

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
	os.Exit(1)
}

func runCLI(db *gorm.DB, cmd string, args []string) {
	switch cmd {
	case "create-user":
		cliCreateUser(db, args)
	case "make-admin":
		cliMakeAdmin(db, args)
	default:
		fail("Perintah tidak dikenal: %s\n\n%s", cmd, usage)
	}
}

// parseArgs memisahkan argumen biasa dari opsi --nama=nilai / --nama nilai / --admin.
func parseArgs(args []string) (pos []string, opts map[string]string) {
	opts = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		key := strings.TrimPrefix(a, "--")
		if k, v, found := strings.Cut(key, "="); found {
			opts[k] = v
		} else if key == "name" && i+1 < len(args) {
			opts[key] = args[i+1]
			i++
		} else {
			opts[key] = "true"
		}
	}
	return pos, opts
}

var stdin = bufio.NewReader(os.Stdin)

// readSecret membaca satu baris tanpa menampilkannya (stty -echo di Linux/macOS).
// Bila stty tidak ada (mis. Windows), input tetap terbaca tetapi terlihat di layar.
func readSecret(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	off := exec.Command("stty", "-echo")
	off.Stdin = os.Stdin
	hidden := off.Run() == nil
	line, err := stdin.ReadString('\n')
	if hidden {
		on := exec.Command("stty", "echo")
		on.Stdin = os.Stdin
		_ = on.Run()
		fmt.Fprintln(os.Stderr)
	}
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func cliCreateUser(db *gorm.DB, args []string) {
	pos, opts := parseArgs(args)
	if len(pos) != 1 {
		fail("Pemakaian: create-user <email> [--name=Nama] [--admin]")
	}
	email := strings.TrimSpace(pos[0])
	if !handler.ValidEmail(email) {
		fail("Email tidak valid.")
	}
	var n int64
	db.Model(&model.User{}).Where("email = ?", email).Count(&n)
	if n > 0 {
		fail("Email sudah terdaftar.")
	}

	pw, err := readSecret("Password (min. 8 karakter): ")
	if err != nil {
		fail("Gagal membaca password: %v", err)
	}
	if len([]rune(pw)) < 8 {
		fail("Password minimal 8 karakter.")
	}
	if len(pw) > 72 {
		fail("Password maksimal 72 karakter.")
	}
	again, err := readSecret("Ulangi password: ")
	if err != nil || again != pw {
		fail("Password tidak sama.")
	}

	name := strings.TrimSpace(opts["name"])
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	role := model.RoleUser
	if v := opts["admin"]; v != "" && v != "false" {
		role = model.RoleAdmin
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		fail("Gagal membuat hash password: %v", err)
	}
	u := model.User{Name: name, Email: email, Password: hash, Role: role}
	if err := db.Create(&u).Error; err != nil {
		fail("Gagal menyimpan akun: %v", err)
	}
	if role == model.RoleAdmin {
		fmt.Printf("Akun %s dibuat (admin).\n", email)
	} else {
		fmt.Printf("Akun %s dibuat.\n", email)
	}
}

func cliMakeAdmin(db *gorm.DB, args []string) {
	pos, _ := parseArgs(args)
	if len(pos) != 1 {
		fail("Pemakaian: make-admin <email>")
	}
	var u model.User
	if err := db.Where("email = ?", strings.TrimSpace(pos[0])).Take(&u).Error; err != nil {
		fail("Akun tidak ditemukan.")
	}
	if err := db.Model(&model.User{}).Where("id = ?", u.ID).Update("role", model.RoleAdmin).Error; err != nil {
		fail("Gagal mengubah peran: %v", err)
	}
	fmt.Printf("%s sekarang admin.\n", u.Email)
}
