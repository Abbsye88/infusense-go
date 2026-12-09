package handler

import (
	"encoding/json"
	"testing"
	"time"
)

func mustBody(t *testing.T, s string) body {
	t.Helper()
	var b body
	if err := json.Unmarshal([]byte(s), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBodyInteger(t *testing.T) {
	b := mustBody(t, `{"a":30,"b":"45","c":1.5,"d":"x","e":null,"f":"","g":true}`)
	cases := []struct {
		key  string
		want int
		kind kind
	}{
		{"a", 30, fOK}, {"b", 45, fOK}, {"c", 0, fBad}, {"d", 0, fBad},
		{"e", 0, fAbsent}, {"f", 0, fAbsent}, {"zzz", 0, fAbsent}, {"g", 0, fBad},
	}
	for _, c := range cases {
		got, k := b.integer(c.key)
		if got != c.want || k != c.kind {
			t.Errorf("integer(%q) = %d,%v; want %d,%v", c.key, got, k, c.want, c.kind)
		}
	}
}

func TestBodyBoolean(t *testing.T) {
	b := mustBody(t, `{"a":true,"b":false,"c":1,"d":"0","e":"ya","f":null}`)
	cases := []struct {
		key  string
		want bool
		kind kind
	}{
		{"a", true, fOK}, {"b", false, fOK}, {"c", true, fOK}, {"d", false, fOK},
		{"e", false, fBad}, {"f", false, fAbsent}, {"zzz", false, fAbsent},
	}
	for _, c := range cases {
		got, k := b.boolean(c.key)
		if got != c.want || k != c.kind {
			t.Errorf("boolean(%q) = %v,%v; want %v,%v", c.key, got, k, c.want, c.kind)
		}
	}
}

func TestBodyStringTrimsButPasswordDoesNot(t *testing.T) {
	b := mustBody(t, `{"name":"  Budi  ","blank":"   ","pw":"  spasi  "}`)
	if s, k := b.str("name"); s != "Budi" || k != fOK {
		t.Errorf("str(name) = %q,%v", s, k)
	}
	if _, k := b.str("blank"); k != fAbsent {
		t.Errorf("string kosong harus dianggap tidak ada, dapat %v", k)
	}
	if s, k := b.strRaw("pw"); s != "  spasi  " || k != fOK {
		t.Errorf("strRaw(pw) = %q,%v", s, k)
	}
}

func TestValidEmail(t *testing.T) {
	ok := []string{"a@b.co", "dapit@example.com", "x.y+z@mail.example.org"}
	bad := []string{"", "tanpa-at", "a@b", "Nama <a@b.co>", "a b@c.de", "@b.co"}
	for _, s := range ok {
		if !ValidEmail(s) {
			t.Errorf("%q seharusnya valid", s)
		}
	}
	for _, s := range bad {
		if ValidEmail(s) {
			t.Errorf("%q seharusnya tidak valid", s)
		}
	}
}

func TestDeviceCodeRegex(t *testing.T) {
	for _, s := range []string{"ESP32-INFUS01", "a_b-C9"} {
		if !deviceCodeRe.MatchString(s) {
			t.Errorf("%q seharusnya valid", s)
		}
	}
	for _, s := range []string{"", "a/b", "a+b", "a#b", "spasi x", "titik."} {
		if deviceCodeRe.MatchString(s) {
			t.Errorf("%q seharusnya ditolak (aman untuk topic MQTT)", s)
		}
	}
}

func TestPasswordProblem(t *testing.T) {
	if passwordProblem("pendek") == "" {
		t.Error("password < 8 karakter harus ditolak")
	}
	if passwordProblem("12345678") != "" {
		t.Error("8 karakter harus diterima")
	}
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'a'
	}
	if passwordProblem(string(long)) == "" {
		t.Error("> 72 byte harus ditolak (batas bcrypt)")
	}
}

func TestPaginated(t *testing.T) {
	m := paginated([]int{1, 2}, 25, 3, 10)
	if m["last_page"] != 3 || m["total"] != int64(25) || m["from"] != 21 || m["to"] != int64(25) {
		t.Errorf("paginated tidak sesuai: %v", m)
	}
	e := paginated([]int{}, 0, 1, 10)
	if e["from"] != nil || e["to"] != nil || e["last_page"] != 1 {
		t.Errorf("paginated kosong tidak sesuai: %v", e)
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter(3, 50*time.Millisecond)
	for i := 0; i < 3; i++ {
		if ok, _ := l.allow("k"); !ok {
			t.Fatalf("permintaan ke-%d harus lolos", i+1)
		}
	}
	if ok, retry := l.allow("k"); ok || retry < 1 {
		t.Fatalf("permintaan ke-4 harus ditolak, ok=%v retry=%d", ok, retry)
	}
	if ok, _ := l.allow("lain"); !ok {
		t.Fatal("kunci lain tidak boleh ikut terblokir")
	}
	time.Sleep(60 * time.Millisecond)
	if ok, _ := l.allow("k"); !ok {
		t.Fatal("setelah jendela lewat harus lolos lagi")
	}
}

func TestVErrorsKeepsFirstMessage(t *testing.T) {
	v := newV()
	v.add("email", "Email wajib diisi.")
	v.add("password", "Password wajib diisi.")
	if !v.any() || v.keys[0] != "email" || v.m["email"][0] != "Email wajib diisi." {
		t.Fatalf("urutan galat tidak terjaga: %+v", v)
	}
}
