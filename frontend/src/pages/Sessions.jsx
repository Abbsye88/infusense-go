import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Plus, Play, Flag } from 'lucide-react';
import { laravel, errorText } from '../api/client';
import { Empty, Notice } from '../components';
import { ALL, usePoll } from '../live';

const label = { created: 'Dibuat', active: 'Aktif', finished: 'Selesai' };
const fmt = iso => (iso ? new Date(iso).toLocaleString('id-ID') : '—');

export default function Sessions() {
  const data = usePoll(async () => {
    const [s, d] = await Promise.all([laravel.get('/sessions', ALL), laravel.get('/devices', ALL)]);
    return { sessions: s.data.data || [], devices: d.data.data || [] };
  }, 8000);
  const sessions = data.data?.sessions ?? [];
  const devices = data.data?.devices ?? [];
  const [form, setForm] = useState({ device_id: '', fluid_name: '', initial_weight_gram: '', target_rate_tpm: 20 });
  const [msg, setMsg] = useState(null);
  const [busy, setBusy] = useState(false);
  const set = k => e => setForm(f => ({ ...f, [k]: e.target.value }));

  async function create(e) {
    e.preventDefault(); setBusy(true); setMsg(null);
    try {
      await laravel.post('/sessions', { ...form, device_id: Number(form.device_id || devices[0]?.id) });
      setForm(f => ({ ...f, fluid_name: '', initial_weight_gram: '' })); data.reload();
    } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
    finally { setBusy(false); }
  }

  async function start(s) {
    setMsg(null);
    try {
      await laravel.patch(`/sessions/${s.id}/start`);
    } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); return; }
    // Terapkan target sesi ke perangkat (terbaik-usaha; perangkat bisa saja sedang offline).
    try {
      await laravel.post(`/devices/${s.device_id}/commands`, { target_rate_tpm: s.target_rate_tpm });
      setMsg({ kind: 'success', text: `Sesi #${s.id} dimulai dan target ${s.target_rate_tpm} TPM dikirim ke perangkat.` });
    } catch {
      setMsg({ kind: 'warn', text: `Sesi #${s.id} dimulai, tetapi target ${s.target_rate_tpm} TPM belum terkirim. Atur manual di Monitoring.` });
    }
    data.reload();
  }
  async function finish(s) {
    if (!window.confirm(`Selesaikan sesi #${s.id}? Perekaman data berhenti.`)) return;
    try { await laravel.patch(`/sessions/${s.id}/finish`); data.reload(); } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
  }

  return <div className="page">
    <div className="page-heading"><div><div className="eyebrow">SESI</div><h1>Sesi infus</h1><p>Data sensor hanya direkam ke riwayat saat ada sesi aktif.</p></div></div>
    <Notice kind={msg?.kind}>{msg?.text}</Notice>
    {devices.length === 0 && data.loaded
      ? <Empty title="Belum ada perangkat" text="Daftarkan perangkat sebelum membuat sesi."><Link to="/devices" className="btn btn-primary">Daftarkan perangkat</Link></Empty>
      : <form className="panel form-row" onSubmit={create}>
        <label className="field"><span>Perangkat</span><select className="input" value={form.device_id || devices[0]?.id || ''} onChange={set('device_id')}>
          {devices.map(d => <option key={d.id} value={d.id}>{d.device_name} ({d.device_code})</option>)}</select></label>
        <label className="field"><span>Nama cairan</span><input className="input" value={form.fluid_name} onChange={set('fluid_name')} required maxLength={120} placeholder="Air / NaCl 0,9%"/></label>
        <label className="field"><span>Berat cairan awal (g)</span><input className="input" type="number" min="1" step="any" value={form.initial_weight_gram} onChange={set('initial_weight_gram')} required placeholder="500"/>
          <small className="hint">Isi cairan saja, tanpa kantong. 1 g ≈ 1 mL.</small></label>
        <label className="field"><span>Target (TPM)</span><input className="input" type="number" min="1" max="200" value={form.target_rate_tpm} onChange={set('target_rate_tpm')} required/></label>
        <button className="btn btn-primary" disabled={busy}><Plus size={16}/> Buat sesi</button>
      </form>}
    <section className="panel gap-top">
      {sessions.length === 0 ? <p className="muted-block">Belum ada sesi.</p> :
        <div className="table-wrap"><table className="table"><thead><tr><th>#</th><th>Perangkat</th><th>Cairan</th><th>Awal (g)</th><th>Target</th><th>Mulai</th><th>Status</th><th/></tr></thead><tbody>
          {sessions.map(s => <tr key={s.id}><td>{s.id}</td><td>{s.device?.device_name}</td><td>{s.fluid_name}</td><td>{s.initial_weight_gram}</td><td>{s.target_rate_tpm} TPM</td><td>{fmt(s.started_at)}</td>
            <td><span className={`tag ${s.status === 'active' ? 'tag-ok' : ''}`}>{label[s.status]}</span></td>
            <td className="right">
              {s.status === 'created' && <button className="btn btn-ghost" onClick={() => start(s)}><Play size={14}/> Mulai</button>}
              {s.status === 'active' && <button className="btn btn-ghost" onClick={() => finish(s)}><Flag size={14}/> Selesai</button>}
            </td></tr>)}
        </tbody></table></div>}
    </section>
  </div>;
}
