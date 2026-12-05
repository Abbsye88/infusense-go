# InfusesHub — Pemantauan & Kendali Infus IoT

Prototipe **akademik** (bukan untuk pasien/klinis) yang terhubung ke firmware ESP32 lewat MQTT.

## Arsitektur
```
ESP32 (HX711, photodiode, servo) --MQTT/TLS--> broker <--MQTT-- server Go (Fiber) <-- React (browser)
```
- **Go Fiber (satu server)**: login, akun, perangkat, sesi infus, otorisasi, **dan** jembatan MQTT (menerima telemetri,
  menyimpannya saat ada sesi aktif, mem-publish perintah). Tidak ada PHP/Laravel lagi.
- **React + Vite**: dashboard, monitoring & kendali, perangkat, sesi. Hanya bicara ke server Go (`/api`).
- **MySQL**: `users`, `devices`, `infusion_sessions`, `api_tokens` (token login), `sensor_readings`, `control_commands`, `alerts`.
  Semua tabel dibuat/diperbarui otomatis saat server Go start.
- Tidak ada mode demo. Semua angka berasal dari perangkat; tanpa data, UI menampilkan "—".

Kontrak pesan: `docs/mqtt-contract.md` · API: `docs/openapi.yaml` · Firmware: `iot/esp32/` · **Deploy: `docs/DEPLOY.md`**.

## Jalankan lokal
Prasyarat: MySQL, Go 1.25+, Node 20+.
```bash
mysql -u root -p -e "CREATE DATABASE infusense CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
cd backend-fiber && go mod tidy && go run ./cmd/api create-user kamu@email.com --name="Nama" --admin   # sekali: akun admin pertama
cd backend-fiber && go run ./cmd/api                      # server di http://127.0.0.1:8000 (cek: curl 127.0.0.1:8000/api/status)
cd frontend && npm install && npm run dev                 # buka http://localhost:5173 (/api diproxy ke Go :8000)
```
Semua pengaturan ada di `backend-fiber/.env` (salin dari `.env.example`): database, `MQTT_URL` (sesuai broker yang dipakai firmware),
`ALLOW_REGISTRATION`, dll.

Perintah akun (password diminta lewat prompt, tidak muncul di layar):
```bash
cd backend-fiber
go run ./cmd/api create-user kamu@email.com --name="Nama" --admin   # buat akun (tanpa --admin = akun biasa)
go run ./cmd/api make-admin email@kamu.com                          # jadikan akun yang sudah ada sebagai admin
```
Kalau database ini sisa versi Laravel, tabel `users`, `devices`, dan `infusion_sessions` dipakai apa adanya (password lama tetap
berlaku); semua orang cukup login ulang. Bila kolom `role` belum ada, akun **tertua** otomatis jadi admin.

Lalu: login → **Kalibrasi load cell** (sekali, atau tiap load cell diganti/dipindah) → Perangkat (kode = `DEVICE_ID` firmware, mis.
`ESP32-INFUS01`) → nyalakan ESP32 → Sesi infus → Mulai. Panduan lengkap cara kerja dan kalibrasi: **`docs/PANDUAN.md`**.

## Akun & peran
- **Admin**: menambah/menghapus akun, reset password, mengubah peran (menu *Akun pengguna*); melihat dan mengendalikan **semua**
  perangkat; mendaftarkan perangkat atas nama akun lain.
- **Akun biasa**: melihat perangkatnya sendiri **dan perangkat milik admin** (perangkat bersama), beserta sesinya. Untuk perangkat itu
  bisa mengganti nama, membuat/memulai/menyelesaikan sesi, memantau, mengatur target, servo, Tare, tutup darurat, dan kalibrasi load cell.
  Tidak bisa menghapus perangkat milik admin, memindahkan pemilik, atau melihat perangkat akun biasa lain.
- Pendaftaran publik tetap tertutup (`ALLOW_REGISTRATION=false`). Peran tidak pernah bisa dipilih lewat pendaftaran publik.

## Pindah perangkat di Ringkasan & Monitoring
Kalau ada lebih dari satu perangkat, pemilih perangkat muncul di kanan atas halaman **Ringkasan** dan **Monitoring & kendali**
(perangkat dengan sesi aktif diberi penanda ● dan admin juga melihat nama pemilik). Pilihan dibagi antar kedua halaman dan diingat
di browser. Memulai sesi baru di perangkat lain **tidak** lagi menggeser tampilan: sesi aktif dicari per perangkat. Bila belum
memilih, yang tampil adalah perangkat dengan sesi aktif, lalu perangkat pertama.

## Supaya web terasa ringan
- **Server Go** melayani banyak request sekaligus tanpa pengaturan tambahan, jadi dashboard yang memanggil API terus-menerus tidak
  perlu trik khusus.
- **Polling**: browser mengambil data berurutan (tidak menumpuk saat server lambat), berhenti saat tab tidak terlihat, melambat bila server
  error, dan tidak menggambar ulang grafik bila datanya sama. Kartu angka diperbarui tiap 2 dtk di Ringkasan dan tiap 1 dtk di Monitoring.
- **LCD I2C**: firmware hanya mengirim karakter yang berubah, jadi loop utama (servo, sensor, MQTT) tidak tertahan oleh I2C. Bus bawaan
  100 kHz; `I2C_CLOCK_HZ` boleh dicoba 400000 bila LCD tetap tampil normal.
- **Jeda dari alat ke web** = interval kirim alat (0,4 dtk) + perjalanan ke broker dan kembali + interval polling. Broker publik di internet
  (`broker.hivemq.com`) menambah ratusan milidetik dua kali; broker di jaringan lokal jauh lebih cepat.

## Indikator LED & buzzer
Firmware menyalakan LED hijau (sisa >= 30%), kuning (15-30%), merah (< 15%) dan buzzer (< 10%), lalu melaporkan keadaannya di
telemetri. Dashboard menampilkannya di Ringkasan dan Monitoring beserta peringatan. Persen dihitung dari `kapasitasCairan` di
firmware (bawaan 500 mL; ubah lewat Serial `c<mL>`). Firmware lama tanpa field ini tetap jalan: indikator tampil "—".

## Kalibrasi load cell
Menu **Kalibrasi load cell** (admin dan pemilik perangkat) memandu 4 langkah: kosongkan + set nol → pasang beban referensi + kalibrasi →
verifikasi → selesai. Hanya jalan saat perangkat online dan **tidak ada sesi aktif**. Perintah `ZERO`/`CALIBRATE` lewat MQTT ke
firmware yang sudah ada; faktor kalibrasi tersimpan di flash ESP32. Alternatif tanpa web: Serial Monitor (`z`, `k500`, `r`, `t`).

## Tes
```bash
cd backend-fiber && go test ./...                      # parser telemetri, validasi perintah, auth, helper API
```

## Batasan keselamatan
Servo hobi dan dashboard web bukan pengendali infus medis. Jangan dipakai pada pasien. Tombol "tutup darurat"
di web bergantung pada WiFi, broker, dan server; tidak menggantikan pengaman fisik.

