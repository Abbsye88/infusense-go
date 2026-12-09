import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Check, Gauge, Monitor, Scale, ShieldCheck } from 'lucide-react';
import { ConnectionPill, Empty, Notice, StatCard } from '../components';
import { laravel, errorText } from '../api/client';
import { ALL, connectionLabel, connectionState, num, usePoll } from '../live';

const MAX_GRAM = 5000; // kapasitas load cell (MAX_GRAM di firmware)
const OK_PCT = 1;      // selisih <= 1%: akurat
const WARN_PCT = 2;    // selisih <= 2%: masih bisa diterima

// Alur: 1) kosongkan + Set nol (ZERO)  2) pasang beban referensi + Kalibrasi  3) verifikasi  4) selesai.
// Semua perintah lewat server Go (pemilik perangkat atau admin) -> MQTT -> firmware (doZero / doCalibrate).
// Firmware tidak mengirim balasan "berhasil/gagal" lewat MQTT; hasil kalibrasi dikenali dari
// cal_factor di telemetri berikutnya (berubah = diterima) dan dibuktikan lewat pembacaan berat.
export default function Calibration() {
  const devs = usePoll(async () => {
    const [d, s] = await Promise.all([laravel.get('/devices', ALL), laravel.get('/sessions', ALL)]);
    return { devices: d.data.data || [], sessions: s.data.data || [] };
  }, 10000);
  const devices = devs.data?.devices ?? [];
  const [pickedId, setPickedId] = useState(null);
  const device = devices.find(d => d.id === pickedId) || devices[0] || null;
  const deviceId = device?.id ?? null;
  const activeSession = (devs.data?.sessions ?? []).find(s => s.device_id === deviceId && s.status === 'active') || null;

  const latestPoll = usePoll(() => (deviceId ? laravel.get(`/devices/${deviceId}/latest`).then(r => r.data) : null), 1000, [deviceId]);
  const latest = latestPoll.data;
  const state = connectionState({ device, latest, latestError: latestPoll.error, baseError: devs.error });
  const live = state === 'online' ? latest : null;

  const raw = live?.raw_value ?? null;
  const calFactor = live?.cal_factor ?? null;
  const calibrated = calFactor != null && calFactor !== 0;

  // Fluktuasi pembacaan mentah (8 sampel terakhir) sebagai petunjuk beban sudah diam.
  const [samples, setSamples] = useState([]);
  useEffect(() => { setSamples([]); }, [deviceId]);
  useEffect(() => { if (raw != null) setSamples(s => [...s.slice(-7), raw]); }, [latest?.last_seen]);
  const spread = samples.length ? Math.max(...samples) - Math.min(...samples) : null;
  const steady = samples.length >= 5 && raw != null && Math.abs(raw) > 1000 && spread <= Math.abs(raw) / 100;

  const [gramStr, setGramStr] = useState('500');
  const [testStr, setTestStr] = useState('');
  const [zeroDone, setZeroDone] = useState(false);
  const [cal, setCal] = useState({ phase: 'idle' }); // idle | waiting | ok | nochange
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState(null);
  useEffect(() => { setZeroDone(false); setCal({ phase: 'idle' }); setMsg(null); }, [deviceId]);

  const gram = Number(gramStr);
  const gramOk = Number.isFinite(gram) && gram > 0 && gram <= MAX_GRAM;
  const estFactor = gramOk && raw != null ? raw / gram : null;
  const loadSeen = estFactor != null && Math.abs(estFactor) >= 1; // sama dengan syarat firmware (|faktor| >= 1)

  const testGram = Number(testStr || (cal.phase === 'ok' ? cal.gram : gramStr));
  const testOk = Number.isFinite(testGram) && testGram > 0;
  const errPct = calibrated && testOk && live ? ((live.weight_gram - testGram) / testGram) * 100 : null;
  const verdict = errPct == null ? null : Math.abs(errPct) <= OK_PCT ? 'ok' : Math.abs(errPct) <= WARN_PCT ? 'warn' : 'bad';

  const canSend = !!live && !activeSession && !busy;

  async function send(body) {
    setBusy(true); setMsg(null);
    try { await laravel.post(`/devices/${deviceId}/commands`, body); return true; }
    catch (e) { setMsg({ kind: 'error', text: errorText(e, 'Gagal mengirim perintah.') }); return false; }
    finally { setBusy(false); }
  }

  async function doZero() {
    if (!window.confirm('Set nol: titik nol timbangan diambil dari pembacaan SAAT INI. Pastikan timbangan benar-benar kosong. Lanjutkan?')) return;
    if (await send({ action: 'ZERO' })) {
      setZeroDone(true); setCal({ phase: 'idle' });
      setMsg({ kind: 'success', text: 'Perintah set nol terkirim. Pembacaan mentah di bawah harus turun mendekati 0.' });
    }
  }

  async function doCalibrate() {
    if (!window.confirm(`Kalibrasi dengan beban ${gram} g?\n\nFaktor kalibrasi baru akan MENIMPA yang tersimpan di memori flash ESP32. Pastikan beban ${gram} g benar-benar ada di timbangan dan diam.`)) return;
    const prev = live.cal_factor;
    if (await send({ action: 'CALIBRATE', calibrate_gram: gram })) setCal({ phase: 'waiting', prev, gram });
  }

  // Menunggu cal_factor berubah (tanda perangkat menerima & menyimpan kalibrasi).
  useEffect(() => {
    if (cal.phase !== 'waiting') return undefined;
    if (calFactor != null && calFactor !== cal.prev) { setCal(c => ({ ...c, phase: 'ok', factor: calFactor })); return undefined; }
    const t = setTimeout(() => setCal(c => (c.phase === 'waiting' ? { ...c, phase: 'nochange' } : c)), 10000);
    return () => clearTimeout(t);
  }, [cal.phase, calFactor]);

  if (devs.loaded && !devs.error && devices.length === 0) {
    return <div className="page"><div className="page-heading"><div><h1>Kalibrasi load cell</h1></div></div>
      <Empty icon={Monitor} title="Belum ada perangkat" text="Daftarkan perangkat dulu, lalu nyalakan ESP32."><Link to="/devices" className="btn btn-primary">Daftarkan perangkat</Link></Empty></div>;
  }

  const step = (n, done) => <div className="step-badge">{done ? <Check size={15}/> : n}</div>;

  return <div className="page">
    <div className="page-heading"><div><div className="eyebrow">{device ? device.device_code : 'KALIBRASI'}</div><h1>Kalibrasi load cell</h1>
      <p>Mengajari HX711 berapa hitungan sinyal yang setara 1 gram. Hasilnya disimpan di memori flash ESP32 dan bertahan setelah dimatikan.</p></div>
      <div className="heading-actions">
        {devices.length > 1 && <select className="input input-sm" value={deviceId ?? ''} onChange={e => setPickedId(Number(e.target.value))}>
          {devices.map(d => <option key={d.id} value={d.id}>{d.device_name} ({d.device_code})</option>)}</select>}
        <ConnectionPill state={state} label={connectionLabel[state]}/></div></div>

    {state !== 'online' && devs.loaded && <Notice kind="warn">Langkah kalibrasi dimatikan sampai perangkat mengirim data. Nyalakan ESP32 dan tunggu status berubah jadi “Perangkat terhubung”.</Notice>}
    {activeSession && <Notice kind="warn">Perangkat ini punya sesi infus aktif (#{activeSession.id}). Kalibrasi mengubah acuan berat, jadi selesaikan sesinya dulu di <Link to="/sessions">Sesi infus</Link>.</Notice>}
    {live && !live.weight_ok && <Notice kind="error"><b>HX711 tidak merespons.</b> Cek kabel DT/SCK sebelum kalibrasi.</Notice>}
    <Notice kind={msg?.kind}>{msg?.text}</Notice>

    <div className="stats-grid">
      <StatCard label="Pembacaan mentah (raw)" value={raw == null ? '—' : String(raw)} unit="" caption={spread == null ? 'Selisih dari titik nol' : `Fluktuasi ±${spread} · ${steady ? 'stabil' : 'belum stabil'}`} icon={Gauge} tone="purple"/>
      <StatCard label="Faktor kalibrasi" value={calFactor == null ? '—' : num(calFactor, 2)} unit={calFactor == null ? '' : 'hitungan/g'} caption={calFactor == null ? 'Dari perangkat' : calibrated ? 'Tersimpan di flash' : 'Belum dikalibrasi'} icon={Scale} tone="blue"/>
      <StatCard label="Berat bersih" value={num(live?.weight_gram)} unit="g" caption={calibrated ? 'Setelah titik nol/tare' : 'Selalu 0 sebelum dikalibrasi'} icon={Gauge} tone="green"/>
      <StatCard label="Berat total" value={num(live?.gross_gram)} unit="g" caption="Terhadap titik nol (boot/ZERO)" icon={ShieldCheck} tone="orange"/>
    </div>

    <div className="cal-steps">
      <section className={`panel cal-step ${zeroDone ? 'done' : ''}`}>
        {step(1, zeroDone)}
        <div className="step-body">
          <h3>Kosongkan timbangan, lalu set nol</h3>
          <p>Lepas semua beban: kantong infus, wadah, dan apa pun yang bukan bagian tetap alat. Kalau memakai dudukan atau gantungan saat menimbang, biarkan terpasang. Pastikan tidak ada getaran atau angin, lalu tekan tombol di bawah.</p>
          <div className="row"><button className="btn btn-primary" disabled={!canSend} onClick={doZero}>Set nol (ZERO)</button>
            <span className="muted-inline">Raw sekarang: <b>{raw ?? '—'}</b> (harus mendekati 0 setelah set nol)</span></div>
        </div>
      </section>

      <section className={`panel cal-step ${cal.phase === 'ok' ? 'done' : ''}`}>
        {step(2, cal.phase === 'ok')}
        <div className="step-body">
          <h3>Pasang beban referensi, lalu kalibrasi</h3>
          <p>Letakkan beban yang massanya <b>kamu ketahui pasti</b> di titik yang sama dengan tempat kantong infus nanti. Tunggu sampai angka raw diam, isi massanya, lalu kalibrasi. Beban 20–100% dari kapasitas (maks {MAX_GRAM} g) memberi hasil yang baik; semakin dekat ke berat kantong yang akan dipakai, semakin baik.</p>
          <div className="form-row">
            <label className="field"><span>Massa beban referensi (gram)</span>
              <input className="input" type="number" min="1" max={MAX_GRAM} step="any" value={gramStr} onChange={e => setGramStr(e.target.value)} disabled={!live}/>
              <small className="hint">Timbang dulu dengan timbangan dapur/lab yang terpercaya bila tidak yakin.</small></label>
            <div className="readout">
              <div><small>BEBAN TERDETEKSI</small><b className={loadSeen ? 'status-ok' : 'status-muted'}>{raw == null ? '—' : loadSeen ? 'Ya' : 'Belum'}</b></div>
              <div><small>PERKIRAAN FAKTOR (RAW ÷ GRAM)</small><b>{estFactor == null ? '—' : num(estFactor, 2)}</b></div>
              <div><small>KESTABILAN</small><b className={steady ? 'status-ok' : 'status-muted'}>{samples.length < 5 ? 'Mengukur…' : steady ? 'Stabil' : 'Belum stabil'}</b></div>
            </div>
            <button className="btn btn-primary" disabled={!canSend || !gramOk || !loadSeen || cal.phase === 'waiting'} onClick={doCalibrate}>{cal.phase === 'waiting' ? 'Menunggu perangkat…' : 'Kalibrasi sekarang'}</button>
          </div>
          {!gramOk && gramStr !== '' && <small className="hint bad">Massa harus lebih dari 0 dan maksimal {MAX_GRAM} g.</small>}
          {cal.phase === 'ok' && <Notice kind="success">Perangkat menerima kalibrasi. Faktor baru: <b>{num(cal.factor, 4)}</b> hitungan/g (sebelumnya {cal.prev ? num(cal.prev, 4) : 'belum ada'}). Lanjut verifikasi di langkah 3.</Notice>}
          {cal.phase === 'nochange' && <Notice kind="warn"><b>Faktor tidak berubah dalam 10 detik.</b> Kemungkinan perangkat menolak (pembacaan belum stabil/terlalu berisik, atau beban tidak terdeteksi), perintah tidak sampai, atau hasilnya kebetulan identik. Alasan pastinya tercetak di Serial Monitor ESP32, misalnya “Terlalu berisik/belum stabil” atau “Kalibrasi GAGAL”. Pastikan beban diam, lalu coba lagi.</Notice>}
        </div>
      </section>

      <section className={`panel cal-step ${verdict === 'ok' ? 'done' : ''}`}>
        {step(3, verdict === 'ok')}
        <div className="step-body">
          <h3>Verifikasi</h3>
          <p>Dengan beban masih terpasang, berat bersih harus mendekati massa beban. Untuk memastikan, uji juga dengan 1–2 beban lain yang berbeda (misalnya separuh dan dua kali lipat); isi massanya di kolom uji.</p>
          <div className="form-row">
            <label className="field"><span>Massa beban uji (gram)</span>
              <input className="input" type="number" min="1" step="any" value={testStr} onChange={e => setTestStr(e.target.value)} placeholder={cal.phase === 'ok' ? String(cal.gram) : gramStr} disabled={!calibrated}/></label>
            <div className="readout">
              <div><small>TERBACA</small><b>{calibrated ? `${num(live?.weight_gram)} g` : '—'}</b></div>
              <div><small>SELISIH</small><b>{errPct == null ? '—' : `${errPct > 0 ? '+' : ''}${num(errPct, 2)}%`}</b></div>
              <div><small>PENILAIAN</small><b className={verdict === 'ok' ? 'status-ok' : verdict === 'bad' ? 'status-bad' : 'status-muted'}>{verdict === 'ok' ? 'Akurat' : verdict === 'warn' ? 'Cukup' : verdict === 'bad' ? 'Kurang akurat' : '—'}</b></div>
            </div>
          </div>
          <small className="hint">Akurat ≤ {OK_PCT}%, cukup ≤ {WARN_PCT}%. Kalau lebih dari itu: ulangi dari langkah 1, cek apakah beban benar-benar diam dan terletak di titik yang sama, dan periksa baut/kabel load cell.</small>
        </div>
      </section>

      <section className="panel cal-step">
        {step(4, false)}
        <div className="step-body">
          <h3>Selesai: kembalikan ke pemakaian normal</h3>
          <p>Angkat beban dan pasang kantong infus. Gunakan <b>Tare</b> di <Link to="/monitoring">Monitoring &amp; kendali</Link> bila ingin berat bersih 0 g dengan kantong terpasang (Tare tidak mengubah kalibrasi). Faktor kalibrasi tersimpan permanen di ESP32, tetapi titik nol dihitung ulang tiap ESP32 menyala, jadi nyalakan perangkat dengan timbangan kosong atau ulangi langkah 1.</p>
          <Link to="/sessions" className="btn btn-ghost">Lanjut ke Sesi infus</Link>
        </div>
      </section>
    </div>

    <details className="panel gap-top serial-help">
      <summary>Cara lain: lewat Serial Monitor (cadangan, 115200 baud)</summary>
      <p>Kalau MQTT/web bermasalah, kalibrasi bisa dilakukan langsung dari komputer yang terhubung ke ESP32:</p>
      <ol>
        <li>Kosongkan timbangan, kirim <code>z</code> (set nol sebenarnya).</li>
        <li>Pasang beban yang massanya diketahui, tunggu stabil. Kirim <code>r</code> untuk melihat raw dan spread.</li>
        <li>Kirim <code>k500</code> (ganti 500 dengan massa beban dalam gram). Berhasil bila muncul “Kalibrasi OK, faktor = …”.</li>
        <li>Angkat beban lalu kirim <code>t</code> (tare).</li>
      </ol>
    </details>
    <div className="disclaimer"><ShieldCheck size={16}/><span>Prototipe akademik. Kalibrasi mengubah memori flash perangkat dan hanya bisa dilakukan saat tidak ada sesi aktif.</span></div>
  </div>;
}
