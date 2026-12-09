import { memo, useMemo } from 'react';
import { Link } from 'react-router-dom';
import { Activity, AlertTriangle, Bell, Droplets, Gauge, Monitor, ShieldCheck, SlidersHorizontal } from 'lucide-react';
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { StatCard, ConnectionPill, DeviceSwitcher, Empty, IndicatorBadge } from '../components';
import { connectionLabel, connectionState, deriveAlerts, num, remainingMl, useOverview } from '../live';

const timeLabel = iso => new Date(iso).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit', second: '2-digit' });

// Dipisah + memo: kartu angka diperbarui tiap 1-2 dtk, sedangkan grafik hanya perlu digambar ulang
// saat data riwayat (tiap ±5 dtk) berubah. Recharts adalah bagian paling mahal untuk dirender.
const TrendChart = memo(function TrendChart({ data }) {
  return (
    <div className="chart-wrap"><ResponsiveContainer width="100%" height="100%"><AreaChart data={data}>
      <defs><linearGradient id="weightFill" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="#3978ed" stopOpacity={.18}/><stop offset="100%" stopColor="#3978ed" stopOpacity={0}/></linearGradient></defs>
      <CartesianGrid stroke="#edf0f5" vertical={false}/>
      <XAxis dataKey="time" tickLine={false} axisLine={false} tick={{ fontSize: 11, fill: '#98a2b3' }} minTickGap={40}/>
      <YAxis tickLine={false} axisLine={false} tick={{ fontSize: 11, fill: '#98a2b3' }} width={42}/>
      <Tooltip contentStyle={{ border: '1px solid #e9edf3', borderRadius: 12, fontSize: 12 }}/>
      <Area type="monotone" dataKey="weight" name="Berat total (g)" stroke="#3978ed" strokeWidth={2.5} fill="url(#weightFill)" isAnimationActive={false}/>
      <Area type="monotone" dataKey="rate" name="Laju (TPM)" stroke="#8b6de9" strokeWidth={2} fill="none" isAnimationActive={false}/>
      </AreaChart></ResponsiveContainer></div>
  );
});

export default function Dashboard({ user }) {
  const o = useOverview();
  const { device, session, latest, stats } = o;
  const state = connectionState(o);
  const live = state === 'online' ? latest : null; // angka hanya ditampilkan saat data benar-benar segar
  const remaining = live ? remainingMl(session, stats, live) : null;
  const alerts = deriveAlerts(latest, state);
  const chart = useMemo(() => [...o.rows].reverse().map(r => ({ time: timeLabel(r.recorded_at), weight: r.gross_gram, rate: r.drop_rate_tpm })), [o.rows]);
  const today = new Date().toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }).toUpperCase();

  if (o.loaded && !o.baseError && o.devices.length === 0) {
    return <div className="page"><div className="page-heading"><div><div className="eyebrow">{today}</div><h1>Halo, {user.name}</h1></div></div>
      <Empty icon={Monitor} title="Belum ada perangkat" text="Daftarkan perangkat dengan kode yang sama persis dengan DEVICE_ID di firmware ESP32 (mis. ESP32-INFUS01).">
        <Link to="/devices" className="btn btn-primary">Daftarkan perangkat</Link></Empty></div>;
  }

  return <div className="page">
    <div className="page-heading">
      <div><div className="eyebrow">{today}</div><h1>Halo, {user.name}</h1><p>Kondisi sistem pemantauan infus saat ini.</p></div>
      <div className="heading-actions"><DeviceSwitcher devices={o.devices} device={device} activeIds={o.activeDeviceIds} onPick={o.selectDevice}/>
        <ConnectionPill state={state} label={connectionLabel[state]}/>
        <Link to="/monitoring" className="btn btn-primary"><SlidersHorizontal size={16}/> Kendali</Link></div>
    </div>

    <div className="section-title"><div><h2>Ringkasan sistem</h2><p>{device ? `${device.device_name} · ${device.device_code}` : 'Memuat…'}</p></div></div>
    <div className="stats-grid">
      <StatCard label="Perkiraan sisa cairan" value={num(remaining, 0)} unit={remaining == null ? '' : 'ml'}
        caption={session ? 'Dari selisih berat, 1 g ≈ 1 mL' : 'Mulai sesi untuk menghitung'} icon={Droplets} tone="blue" tag={session ? 'Sesi aktif' : null}/>
      <StatCard label="Laju tetesan" value={num(live?.drop_rate_tpm, 0)} unit="TPM"
        caption={live ? `Target ${live.target_tpm} TPM · ${live.status_text}` : 'Photodiode'} icon={Activity} tone="purple"/>
      <StatCard label="Berat total" value={num(live?.gross_gram)} unit="g" caption="HX711 · load cell" icon={Gauge} tone="green"/>
      <StatCard label="Total tetes" value={live ? String(live.total_drops) : '—'} unit="" caption={live ? `Servo ${live.servo_position}° · ${live.auto_mode ? 'otomatis' : 'manual'}` : 'Sejak perangkat menyala'} icon={SlidersHorizontal} tone="orange"/>
    </div>

    <div className="content-grid">
      <section className="panel chart-panel">
        <div className="panel-head"><div><h3>Aktivitas sensor</h3><p>Berat total dan laju tetesan selama sesi aktif</p></div></div>
        <div className="chart-legend"><span><i className="legend-blue"/> Berat total (g)</span><span><i className="legend-purple"/> Laju (TPM)</span></div>
        {chart.length > 1 ? <TrendChart data={chart}/>
          : <p className="muted-block">{session ? 'Menunggu data pertama sesi…' : 'Riwayat grafik direkam saat ada sesi aktif. Mulai sesi di menu Sesi infus.'}</p>}
        <div className="chart-foot"><span>Disimpan tiap ±5 detik per sesi</span><span>Angka kartu diperbarui tiap 2 detik</span></div>
      </section>

      <section className="panel device-panel">
        <div className="panel-head"><div><h3>Status perangkat</h3><p>Kesehatan perangkat keras</p></div></div>
        <div className="device-visual"><div className="device-orbit"><div className="device-core"><Activity size={31}/></div></div>
          <b>ESP32 Controller</b><small>{device?.device_code || '—'}</small>
          <ConnectionPill state={state} label={connectionLabel[state]}/></div>
        <div className="device-metrics">
          <div><span><Gauge size={15}/> HX711</span><b className={live ? (live.weight_ok ? 'status-ok' : 'status-bad') : 'status-muted'}>{live ? (live.weight_ok ? 'Normal' : 'Tidak merespons') : '—'}</b></div>
          <div><span><Activity size={15}/> Photodiode</span><b className={live ? 'status-ok' : 'status-muted'}>{live ? `${live.total_drops} tetes` : '—'}</b></div>
          <div><span><SlidersHorizontal size={15}/> Servo</span><b>{live ? `${live.servo_position}°` : '—'}</b></div>
          <div><span><Droplets size={15}/> Sisa cairan</span><b>{live?.fluid_percent != null ? `${num(live.fluid_percent, 0)}%` : '—'}</b></div>
          <div><span><Bell size={15}/> Indikator</span><b><IndicatorBadge led={live?.led_state} buzzer={live?.buzzer_on}/></b></div>
          <div><span><ShieldCheck size={15}/> Data terakhir</span><b>{latest?.last_seen ? timeLabel(latest.last_seen) : '—'}</b></div>
        </div>
      </section>
    </div>

    <div className="content-grid lower-grid">
      <section className="panel">
        <div className="panel-head"><div><h3>Sesi pemantauan</h3><p>{session ? 'Sesi infus yang sedang berjalan' : 'Tidak ada sesi aktif'}</p></div>
          {session && <span className="status-badge"><i/> Aktif</span>}</div>
        {session ? <>
          <div className="session-info"><div><small>SESI</small><b>#{session.id}</b></div><div><small>PERANGKAT</small><b>{device.device_code}</b></div><div><small>CAIRAN</small><b>{session.fluid_name}</b></div></div>
          <div className="progress-block"><div className="progress-label"><span>Perkiraan sisa</span><b>{remaining == null ? '—' : `${num(remaining, 0)} / ${num(session.initial_weight_gram, 0)} ml`}</b></div>
            <div className="progress-track"><div style={{ width: `${remaining == null ? 0 : Math.min(100, remaining / session.initial_weight_gram * 100)}%` }}/></div>
            <small>Perkiraan dari selisih berat (1 g ≈ 1 mL), bukan pengukuran volume.</small></div>
        </> : <p className="muted-block">Buat dan mulai sesi di menu <Link to="/sessions">Sesi infus</Link> agar data direkam.</p>}
      </section>
      <section className="panel alerts-panel">
        <div className="panel-head"><div><h3>Peringatan</h3><p>Kondisi yang perlu perhatian</p></div></div>
        {alerts.length === 0
          ? <div className="alert-row"><div className="alert-icon success"><ShieldCheck size={17}/></div><div><b>Tidak ada peringatan</b><small>{state === 'online' ? 'Semua pembacaan normal' : 'Menunggu data perangkat'}</small></div></div>
          : alerts.map((a, i) => <div className="alert-row" key={i}><div className={`alert-icon ${a.level === 'danger' ? 'danger' : 'warning'}`}><AlertTriangle size={17}/></div><div><b>{a.title}</b><small>{a.note}</small></div></div>)}
      </section>
    </div>
    <div className="disclaimer"><ShieldCheck size={16}/><span>Prototipe akademik. Tidak untuk penggunaan klinis atau pengendalian infus pasien.</span></div>
  </div>;
}
