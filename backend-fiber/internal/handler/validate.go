package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
)

// ---------------------------------------------------------------------------
// Kumpulan galat validasi: JSON 422 {"message": ..., "errors": {field: [pesan]}}
// (bentuk sama dengan Laravel, jadi errorText() di frontend tetap jalan).
// ---------------------------------------------------------------------------

type vErrors struct {
	keys []string
	m    map[string][]string
}

func newV() *vErrors { return &vErrors{m: map[string][]string{}} }

func (v *vErrors) add(field, message string) {
	if _, ok := v.m[field]; !ok {
		v.keys = append(v.keys, field)
	}
	v.m[field] = append(v.m[field], message)
}

func (v *vErrors) any() bool { return len(v.keys) > 0 }

func (v *vErrors) respond(c fiber.Ctx) error {
	first := "Data tidak valid."
	if len(v.keys) > 0 {
		first = v.m[v.keys[0]][0]
	}
	return c.Status(422).JSON(fiber.Map{"message": first, "errors": v.m})
}

// ---------------------------------------------------------------------------
// Membaca body JSON secara longgar seperti Laravel: angka boleh berupa string numerik,
// boolean boleh 1/0, string dipangkas spasinya, string kosong dianggap tidak ada.
// ---------------------------------------------------------------------------

type body map[string]json.RawMessage

func parseBody(c fiber.Ctx) (body, bool) {
	raw := bytes.TrimSpace(c.Body())
	if len(raw) == 0 {
		return body{}, true
	}
	var b body
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, false
	}
	if b == nil {
		b = body{}
	}
	return b, true
}

type kind int

const (
	fAbsent kind = iota // tidak dikirim / null / string kosong
	fOK                 // ada dan bertipe benar
	fBad                // ada tetapi tipenya salah
)

func (b body) raw(k string) (json.RawMessage, bool) {
	r, ok := b[k]
	if !ok {
		return nil, false
	}
	t := bytes.TrimSpace(r)
	if len(t) == 0 || string(t) == "null" {
		return nil, false
	}
	return json.RawMessage(t), true
}

// has: kuncinya dikirim (walau nilainya kosong). Dipakai untuk field "sometimes".
func (b body) has(k string) bool {
	_, ok := b[k]
	return ok
}

func (b body) str(k string) (string, kind) {
	s, st := b.strRaw(k)
	if st != fOK {
		return "", st
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fAbsent
	}
	return s, fOK
}

// strRaw: tanpa pemangkasan spasi (untuk password).
func (b body) strRaw(k string) (string, kind) {
	r, ok := b.raw(k)
	if !ok {
		return "", fAbsent
	}
	var s string
	if err := json.Unmarshal(r, &s); err != nil {
		return "", fBad
	}
	if s == "" {
		return "", fAbsent
	}
	return s, fOK
}

func (b body) num(k string) (float64, kind) {
	r, ok := b.raw(k)
	if !ok {
		return 0, fAbsent
	}
	var f float64
	if err := json.Unmarshal(r, &f); err == nil {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, fBad
		}
		return f, fOK
	}
	var s string
	if err := json.Unmarshal(r, &s); err == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, fAbsent
		}
		g, perr := strconv.ParseFloat(s, 64)
		if perr != nil || math.IsNaN(g) || math.IsInf(g, 0) {
			return 0, fBad
		}
		return g, fOK
	}
	return 0, fBad
}

func (b body) integer(k string) (int, kind) {
	f, st := b.num(k)
	if st != fOK {
		return 0, st
	}
	if f != math.Trunc(f) || f < -1e9 || f > 1e9 {
		return 0, fBad
	}
	return int(f), fOK
}

func (b body) boolean(k string) (bool, kind) {
	r, ok := b.raw(k)
	if !ok {
		return false, fAbsent
	}
	var v bool
	if err := json.Unmarshal(r, &v); err == nil {
		return v, fOK
	}
	switch string(r) {
	case "1", `"1"`:
		return true, fOK
	case "0", `"0"`:
		return false, fOK
	}
	return false, fBad
}

// ---------------------------------------------------------------------------
// Aturan validasi bersama
// ---------------------------------------------------------------------------

var deviceCodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// ValidEmail dipakai juga oleh perintah CLI create-user.
func ValidEmail(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 190 {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return false
	}
	at := strings.LastIndex(s, "@")
	return at > 0 && strings.Contains(s[at+1:], ".")
}

func tooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }

// reqString: wajib, teks, maksimal max karakter. Mengembalikan "" bila ada galat (sudah dicatat di v).
func reqString(v *vErrors, b body, key, label string, max int) string {
	s, st := b.str(key)
	switch {
	case st == fBad:
		v.add(key, label+" harus berupa teks.")
	case st == fAbsent:
		v.add(key, label+" wajib diisi.")
	case tooLong(s, max):
		v.add(key, fmt.Sprintf("%s maksimal %d karakter.", label, max))
	default:
		return s
	}
	return ""
}

func reqEmail(v *vErrors, b body) string {
	s, st := b.str("email")
	switch {
	case st == fBad:
		v.add("email", "Email harus berupa teks.")
	case st == fAbsent:
		v.add("email", "Email wajib diisi.")
	case !ValidEmail(s):
		v.add("email", "Format email tidak valid.")
	default:
		return s
	}
	return ""
}

// passwordProblem: nil-string bila password boleh dipakai. Min 8 karakter, maks 72 byte (batas bcrypt).
func passwordProblem(p string) string {
	if utf8.RuneCountInString(p) < 8 {
		return "Password minimal 8 karakter."
	}
	if len(p) > 72 {
		return "Password maksimal 72 karakter."
	}
	return ""
}

func reqPassword(v *vErrors, b body, key string) string {
	s, st := b.strRaw(key)
	switch {
	case st == fBad:
		v.add(key, "Password harus berupa teks.")
	case st == fAbsent:
		v.add(key, "Password wajib diisi.")
	default:
		if p := passwordProblem(s); p != "" {
			v.add(key, p)
			return ""
		}
		return s
	}
	return ""
}
