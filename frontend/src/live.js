import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { laravel } from './api/client';

// Ambil semua data (maks 100) untuk daftar yang dipaginasi di Laravel (bawaan 10 per halaman).
export const ALL = { params: { per_page: 100 } };

// Polling ringan: jalankan fn tiap `ms`, simpan hasil terakhir.
//  - Berurutan: permintaan berikutnya baru dijadwalkan SETELAH yang sebelumnya selesai, jadi server yang
//    sedang lambat tidak kebanjiran dan data di layar tidak makin tertinggal.
//  - Berhenti saat tab tidak terlihat, langsung menyegarkan begitu tab dibuka lagi.
//  - Gagal berturut-turut: jeda makin panjang (maks 15 dtk) supaya server yang bermasalah tidak digempur.
//  - Layar tidak dirender ulang bila data hasilnya sama dengan sebelumnya.
// Hasil dikaitkan dengan `deps`: begitu deps berubah (mis. pindah perangkat), data perangkat
// sebelumnya langsung dibuang sehingga tidak pernah tampil sebagai data perangkat baru.
const sameData = (a, b) => { try { return JSON.stringify(a) === JSON.stringify(b); } catch { return false; } };

export function usePoll(fn, ms, deps = []) {
  const key = JSON.stringify(deps);
  const [state, setState] = useState({ key, data: null, error: null, loaded: false });
  const [tick, setTick] = useState(0);
  const fnRef = useRef(fn);
  fnRef.current = fn;
  useEffect(() => {
    let alive = true, running = false, fails = 0, timer = null;
    const hidden = () => typeof document !== 'undefined' && document.hidden;
    const schedule = () => { if (alive) timer = setTimeout(run, fails ? Math.min(ms * 2 ** fails, 15000) : ms); };
    const run = async () => {
      if (!alive || running) return;
      if (hidden()) return;                       // tab tersembunyi: berhenti; visibilitychange melanjutkan
      running = true;
      try {
        const data = await fnRef.current();
        fails = 0;
        if (alive) setState(s => (s.key === key && s.loaded && !s.error && sameData(s.data, data)) ? s : { key, data, error: null, loaded: true });
      } catch (error) {
        fails += 1;
        if (alive) setState(s => ({ key, data: s.key === key ? s.data : null, error, loaded: true }));
      }
      running = false;
      schedule();
    };
    const onVisible = () => { if (!hidden() && alive) { clearTimeout(timer); run(); } };
    document.addEventListener('visibilitychange', onVisible);
    run();
    return () => { alive = false; clearTimeout(timer); document.removeEventListener('visibilitychange', onVisible); };
  }, [key, tick]);
  const fresh = state.key === key ? state : { data: null, error: null, loaded: false };
  return { data: fresh.data, error: fresh.error, loaded: fresh.loaded, reload: () => setTick(n => n + 1) };
}

// Perangkat yang sedang dipilih di Ringkasan & Monitoring. Disimpan di localStorage dan dibagi
// antar halaman, jadi pindah perangkat di satu halaman terbawa ke halaman lainnya.
const PICK_KEY = 'infuseshub_device';
const listeners = new Set();
const readPick = () => {
  try { const v = Number(localStorage.getItem(PICK_KEY)); return Number.isInteger(v) && v > 0 ? v : null; } catch { return null; }
};
let picked = readPick();
export function pickDevice(id) {
  picked = id;
  try { localStorage.setItem(PICK_KEY, String(id)); } catch { /* penyimpanan tidak tersedia: pilihan berlaku sampai halaman dimuat ulang */ }
  listeners.forEach(f => f());
}
const subscribe = f => { listeners.add(f); return () => listeners.delete(f); };
const usePickedId = () => useSyncExternalStore(subscribe, () => picked);

// Data inti untuk Dashboard & Monitoring. Perangkat yang dipantau = pilihan pengguna (pickDevice).
// Kalau belum memilih (atau pilihannya sudah tidak ada), pakai perangkat yang punya sesi aktif,
// lalu perangkat pertama. Sesi aktif dicari PER PERANGKAT, jadi memulai sesi di perangkat lain
// tidak lagi menggeser tampilan dan tidak menimpa perangkat yang sedang dipantau.
const NO_ROWS = []; // identitas stabil supaya React.memo/useMemo tidak batal saat belum ada data

// liveMs = jeda polling telemetri langsung (kartu angka). Daftar perangkat/sesi cukup tiap 15 dtk.
export function useOverview({ liveMs = 2000 } = {}) {
  const base = usePoll(async () => {
    const [d, s] = await Promise.all([laravel.get('/devices', ALL), laravel.get('/sessions', ALL)]);
    return { devices: d.data.data || [], sessions: s.data.data || [], totalSessions: s.data.total ?? 0 };
  }, 15000);
  const pickedId = usePickedId();

  const devices = base.data?.devices ?? [];
  const sessions = base.data?.sessions ?? [];
  const activeDeviceIds = new Set(sessions.filter(x => x.status === 'active').map(x => x.device_id));
  const device = devices.find(d => d.id === pickedId)
    || devices.find(d => activeDeviceIds.has(d.id))
    || devices[0] || null;
  const deviceId = device?.id ?? null;
  const session = (deviceId && sessions.find(x => x.device_id === deviceId && x.status === 'active')) || null;
  const sessionId = session?.id ?? null;

  const latest = usePoll(
    () => (deviceId ? laravel.get(`/devices/${deviceId}/latest`).then(r => r.data) : null), liveMs, [deviceId]);
  const history = usePoll(
    () => (sessionId
      ? Promise.all([
          laravel.get(`/sessions/${sessionId}/readings`, { params: { limit: 120 } }),
          laravel.get(`/sessions/${sessionId}/statistics`),
        ]).then(([r, s]) => ({ rows: r.data, stats: s.data }))
      : null), 5000, [sessionId]);

  return {
    loaded: base.loaded, baseError: base.error, reloadBase: base.reload,
    devices, sessions, totalSessions: base.data?.totalSessions ?? 0,
    device, session, activeDeviceIds, selectDevice: pickDevice,
    latest: latest.data, latestError: latest.error,
    rows: history.data?.rows ?? NO_ROWS, stats: history.data?.stats ?? null,
  };
}

// 'online' | 'offline' | 'waiting' (belum pernah ada data) | 'error' (server tidak terjangkau)
export function connectionState({ device, latest, latestError, baseError }) {
  if (baseError || latestError) return 'error';
  if (!device) return 'waiting';
  if (!latest || !latest.last_seen) return 'waiting';
  return latest.online ? 'online' : 'offline';
}

export const connectionLabel = {
  online: 'Perangkat terhubung',
  offline: 'Perangkat tidak mengirim data',
  waiting: 'Menunggu data perangkat',
  error: 'Server tidak terjangkau',
};

// Sisa cairan = berat cairan awal sesi - (berat total awal sesi - berat total sekarang).
// Berat kantong/selang ikut hilang di kedua sisi sehingga tidak mempengaruhi hasil.
// Asumsi 1 g ~ 1 mL; hanya perkiraan, bukan pengukuran volume.
export function remainingMl(session, stats, latest) {
  if (!session || !stats || !stats.reading_count || latest?.gross_gram == null || !latest.weight_ok) return null;
  const used = Math.max(0, stats.first_gross_gram - latest.gross_gram);
  return Math.max(0, session.initial_weight_gram - used);
}

// Peringatan diturunkan langsung dari data perangkat (bukan data contoh).
export function deriveAlerts(latest, state) {
  const out = [];
  if (state === 'offline') out.push({ level: 'warning', title: 'Perangkat tidak mengirim data', note: 'Cek daya, WiFi, dan broker MQTT' });
  if (state !== 'online' || !latest) return out;
  if (latest.alarm_empty) out.push({ level: 'danger', title: 'Cairan hampir habis', note: 'Servo menjepit selang otomatis' });
  if (latest.buzzer_on) out.push({ level: 'danger', title: 'Cairan tinggal kurang dari 10%', note: 'Buzzer di alat berbunyi. Siapkan penggantian kantong' });
  else if (latest.led_state === 'merah') out.push({ level: 'warning', title: 'Cairan kurang dari 15%', note: 'LED merah di alat menyala' });
  if (latest.overload) out.push({ level: 'danger', title: 'Load cell kelebihan beban', note: 'Melebihi kapasitas 5 kg' });
  if (latest.cal_factor === 0) out.push({ level: 'warning', title: 'Load cell belum dikalibrasi', note: 'Berat terbaca 0 sampai dikalibrasi. Buka menu Kalibrasi load cell' });
  if (!latest.weight_ok) out.push({ level: 'danger', title: 'HX711 tidak merespons', note: 'Cek kabel DT/SCK' });
  if (latest.status_text === 'Cek selg') out.push({ level: 'warning', title: 'Tidak ada tetesan', note: 'Servo sudah terbuka penuh. Cek selang/sensor' });
  else if (latest.status_text === 'HENTI') out.push({ level: 'warning', title: 'Aliran berhenti', note: 'Tidak ada tetesan terdeteksi' });
  return out;
}

export const num = (v, d = 1) => (v == null || Number.isNaN(Number(v)) ? '—' : Number(v).toFixed(d));
