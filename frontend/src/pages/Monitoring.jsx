import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Activity, Gauge, Monitor, RotateCcw, ShieldCheck, Square } from 'lucide-react';
import { ConnectionPill, DeviceSwitcher, Empty, IndicatorBadge, Notice, StatCard } from '../components';
import { laravel, errorText } from '../api/client';
import { connectionLabel, connectionState, deriveAlerts, num, remainingMl, useOverview, usePoll } from '../live';

const SERVO_MIN = 0, SERVO_MAX = 180; // rentang servo di firmware: 0° = buka penuh, 180° = tutup penuh
const describe = p => {
  if (p.target_tpm != null) return `Target ${p.target_tpm} TPM`;
  if (p.servo_target != null) return `Servo manual ${p.servo_target}°`;
  if (p.action === 'CALIBRATE') return `Kalibrasi load cell (beban ${p.calibrate_gram} g)`;
  if (p.action) return { TARE: 'Tare timbangan', ZERO: 'Set nol timbangan', EMERGENCY_CLOSE: 'Tutup darurat' }[p.action] || p.action;
  if (p.auto_mode) return 'Kembali ke otomatis';
  return '—';
};
const parse = s => { try { return JSON.parse(s); } catch { return {}; } };

export default function Monitoring() {
  const o = useOverview({ liveMs: 1000 }); // halaman kendali: angka lebih rapat
  const { device, session, latest, stats } = o;
  const state = connectionState(o);
  const live = state === 'online' ? latest : null;
  const [target, setTarget] = useState('');
  const [servo, setServo] = useState(60);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState(null);

  // Pindah perangkat: kosongkan isian & pesan milik perangkat sebelumnya agar tidak terkirim ke perangkat yang salah.
  const servoFilledFor = useRef(null);
  useEffect(() => { setTarget(''); setServo(60); setMsg(null); servoFilledFor.current = null; }, [device?.id]);
  // Isi awal kolom dari nilai di perangkat. Slider servo hanya diisi SEKALI per perangkat (posisi servo saat ini),
  // supaya tidak melompat saat sedang digeser pengguna.
  useEffect(() => {
    if (!live) return;
    if (target === '') setTarget(String(live.target_tpm));
    if (servoFilledFor.current !== device?.id) { servoFilledFor.current = device?.id; setServo(live.servo_position); }
  }, [live]);

  const cmds = usePoll(() => (device ? laravel.get(`/devices/${device.id}/commands`).then(r => r.data) : []), 5000, [device?.id]);

  async function send(body, label) {
    setBusy(true); setMsg(null);
    try {
      await laravel.post(`/devices/${device.id}/commands`, body);
      setMsg({ kind: 'success', text: `${label}: terkirim ke broker. Pastikan nilai di kartu "Di perangkat" ikut berubah.` });
      cmds.reload();
    } catch (e) { setMsg({ kind: 'error', text: errorText(e, 'Gagal mengirim perintah.') }); }
    finally { setBusy(false); }
  }
  const ask = (text, fn) => { if (window.confirm(text)) fn(); };
  const disabled = busy || !live;

  if (o.loaded && !o.baseError && !device) {
    return <div className="page"><div className="page-heading"><div><h1>Monitoring & kendali</h1></div></div>
      <Empty icon={Monitor} title="Belum ada perangkat" text="Daftarkan perangkat terlebih dahulu."><Link to="/devices" className="btn btn-primary">Daftarkan perangkat</Link></Empty></div>;
  }
  const remaining = live ? remainingMl(session, stats, live) : null;
  const alerts = deriveAlerts(latest, state);
  const t = Number(target);
  const targetOk = Number.isInteger(t) && t >= 1 && t <= 200;

  return <div className="page">
    <div className="page-heading"><div><div className="eyebrow">{device ? device.device_code : ''}</div><h1>Monitoring & kendali</h1>
      <p>Pembacaan langsung dan perintah ke ESP32 lewat MQTT.</p></div>
      <div className="heading-actions"><DeviceSwitcher devices={o.devices} device={device} activeIds={o.activeDeviceIds} onPick={o.selectDevice}/>
        <ConnectionPill state={state} label={connectionLabel[state]}/></div></div>

    {alerts.map((a, i) => <Notice key={i} kind={a.level === 'danger' ? 'error' : 'warn'}><b>{a.title}.</b> {a.note}</Notice>)}
    {state !== 'online' && o.loaded && <Notice kind="warn">Perintah dimatikan sampai perangkat mengirim data lagi.</Notice>}

    <div className="stats-grid">
      <StatCard label="Laju tetesan" value={num(live?.drop_rate_tpm, 0)} unit="TPM" caption={live ? `${num(live.ml_per_hour)} mL/jam` : 'Photodiode'} icon={Activity} tone="purple" tag={live?.status_text}/>
      <StatCard label="Berat total" value={num(live?.gross_gram)} unit="g" caption={live ? `Bersih setelah tare ${num(live.weight_gram)} g` : 'HX711 · load cell'} icon={Gauge} tone="green"/>
      <StatCard label="Perkiraan sisa" value={num(remaining, 0)} unit={remaining == null ? '' : 'ml'} caption={session ? 'Dari selisih berat' : 'Perlu sesi aktif'} icon={Monitor} tone="blue"/>
      <StatCard label="Di perangkat" value={live ? `${live.target_tpm}` : '—'} unit={live ? 'TPM' : ''} caption={live ? `Servo ${live.servo_position}° · ${live.auto_mode ? 'otomatis' : 'MANUAL'}` : 'Target & mode saat ini'} icon={ShieldCheck} tone="orange"/>
    </div>

    <section className="panel indicator-panel">
      <div><small>SISA CAIRAN (MENURUT ALAT)</small>
        <b>{live?.fluid_percent != null ? `${num(live.fluid_percent, 0)}%` : '—'}</b>
        {live?.fluid_capacity != null && <span className="hint"> dari {num(live.fluid_capacity, 0)} mL</span>}</div>
      <div><small>INDIKATOR DI ALAT</small><IndicatorBadge led={live?.led_state} buzzer={live?.buzzer_on}/></div>
      <div className="indicator-legend"><span className="tag tag-ok">Hijau ≥ 30%</span><span className="tag tag-warn">Kuning 15–30%</span><span className="tag tag-bad">Merah &lt; 15%</span><span className="tag tag-bad">Buzzer &lt; 10%</span></div>
    </section>

    <Notice kind={msg?.kind}>{msg?.text}</Notice>
    <div className="control-grid">
      <section className="panel">
        <div className="panel-head"><div><h3>Target laju tetesan</h3><p>Mode otomatis: servo menyesuaikan sendiri (1–200 TPM)</p></div></div>
        <div className="row"><input className="input" type="number" min="1" max="200" value={target} onChange={e => setTarget(e.target.value)} disabled={disabled}/>
          <button className="btn btn-primary" disabled={disabled || !targetOk} onClick={() => send({ target_rate_tpm: t }, 'Target')}>Atur target</button></div>
        <button className="btn btn-ghost btn-block gap-top" disabled={disabled || live?.auto_mode} onClick={() => send({ auto_mode: true }, 'Mode otomatis')}><RotateCcw size={15}/> Kembali ke mode otomatis</button>
      </section>

      <section className="panel">
        <div className="panel-head"><div><h3>Servo manual</h3><p>Mematikan mode otomatis. Rentang {SERVO_MIN}° (buka penuh) – {SERVO_MAX}° (tutup penuh)</p></div><b className="big-num">{servo}°</b></div>
        <input className="range" type="range" min={SERVO_MIN} max={SERVO_MAX} value={servo} onChange={e => setServo(Number(e.target.value))} disabled={disabled}/>
        <button className="btn btn-primary btn-block gap-top" disabled={disabled}
          onClick={() => ask(`Pindahkan servo ke ${servo}° dan matikan mode otomatis?`, () => send({ servo_position: servo }, 'Servo manual'))}>Kirim posisi servo</button>
      </section>

      <section className="panel">
        <div className="panel-head"><div><h3>Timbangan & darurat</h3><p>Tare menetapkan berat saat ini sebagai 0 g</p></div></div>
        <button className="btn btn-ghost btn-block" disabled={disabled}
          onClick={() => ask('Tare: berat bersih saat ini jadi 0 g. Lanjutkan?', () => send({ action: 'TARE' }, 'Tare'))}>Tare timbangan</button>
        <button className="btn btn-danger btn-block gap-top" disabled={disabled}
          onClick={() => ask('Tutup selang sepenuhnya dan matikan mode otomatis?', () => send({ action: 'EMERGENCY_CLOSE' }, 'Tutup darurat'))}><Square size={14}/> Tutup selang (darurat)</button>
        <small className="hint">Tombol ini menutup servo lewat jaringan. Tidak menggantikan penjepit/pengaman fisik.</small>
      </section>
    </div>

    <section className="panel gap-top">
      <div className="panel-head"><div><h3>Riwayat perintah</h3><p>"Terkirim" = diterima broker, bukan bukti perangkat menjalankannya</p></div></div>
      {(cmds.data || []).length === 0 ? <p className="muted-block">Belum ada perintah.</p> :
        <div className="table-wrap"><table className="table"><thead><tr><th>Waktu</th><th>Perintah</th><th>Status</th></tr></thead><tbody>
          {cmds.data.map(c => <tr key={c.id}><td>{new Date(c.created_at).toLocaleString('id-ID')}</td><td>{describe(parse(c.payload))}</td>
            <td><span className={`tag ${c.status === 'sent' ? 'tag-ok' : 'tag-bad'}`}>{c.status === 'sent' ? 'Terkirim' : 'Gagal'}</span></td></tr>)}
        </tbody></table></div>}
    </section>
    <div className="disclaimer"><ShieldCheck size={16}/><span>Prototipe akademik. Tidak untuk penggunaan klinis atau pengendalian infus pasien.</span></div>
  </div>;
}
