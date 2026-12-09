import { useState } from 'react';
import { Check, Pencil, Plus, Trash2, X } from 'lucide-react';
import { laravel, errorText } from '../api/client';
import { Empty, Notice, isAdmin } from '../components';
import { ALL, usePoll } from '../live';

export default function Devices({ user }) {
  const admin = isAdmin(user);
  const list = usePoll(() => laravel.get('/devices', ALL).then(r => r.data.data || []), 10000);
  const users = usePoll(() => (admin ? laravel.get('/users').then(r => r.data) : []), 30000, [admin]);
  const [form, setForm] = useState({ device_code: '', device_name: '', owner_id: '' });
  const [msg, setMsg] = useState(null);
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState(null); // { id, name } saat mengganti nama perangkat
  const set = k => e => setForm(f => ({ ...f, [k]: e.target.value }));

  async function add(e) {
    e.preventDefault(); setBusy(true); setMsg(null);
    try {
      await laravel.post('/devices', { ...form, owner_id: admin && form.owner_id ? Number(form.owner_id) : undefined });
      setForm({ device_code: '', device_name: '', owner_id: '' }); list.reload();
      setMsg({ kind: 'success', text: 'Perangkat terdaftar. Telemetri akan mulai diterima begitu ESP32 mengirim data.' });
    } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
    finally { setBusy(false); }
  }
  async function changeOwner(d, ownerId) {
    setMsg(null);
    try { await laravel.patch(`/devices/${d.id}`, { owner_id: Number(ownerId) }); list.reload(); }
    catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
  }
  async function saveName() {
    const name = editing.name.trim();
    if (!name) { setMsg({ kind: 'error', text: 'Nama perangkat tidak boleh kosong.' }); return; }
    setMsg(null);
    try { await laravel.patch(`/devices/${editing.id}`, { device_name: name }); setEditing(null); list.reload(); }
    catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
  }
  async function remove(d) {
    if (!window.confirm(`Hapus perangkat ${d.device_name}? Semua sesinya ikut terhapus.`)) return;
    try { await laravel.delete(`/devices/${d.id}`); list.reload(); } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
  }

  return <div className="page">
    <div className="page-heading"><div><div className="eyebrow">PERANGKAT</div><h1>Perangkat</h1><p>ESP32 yang dipantau dan dikendalikan lewat web. Perangkat milik admin tampil untuk semua akun.</p></div></div>
    <Notice kind={msg?.kind}>{msg?.text}</Notice>
    <form className="panel form-row" onSubmit={add}>
      <label className="field"><span>Kode perangkat</span>
        <input className="input" value={form.device_code} onChange={set('device_code')} placeholder="ESP32-INFUS01" required maxLength={80} pattern="[A-Za-z0-9_\-]+" title="Huruf, angka, - dan _ saja"/>
        <small className="hint">Harus sama persis dengan DEVICE_ID di firmware.</small></label>
      <label className="field"><span>Nama</span><input className="input" value={form.device_name} onChange={set('device_name')} placeholder="Infus Lab" required maxLength={120}/></label>
      {admin && <label className="field"><span>Pemilik</span>
        <select className="input" value={form.owner_id} onChange={set('owner_id')}>
          <option value="">Saya sendiri</option>
          {(users.data || []).filter(u => u.id !== user.id).map(u => <option key={u.id} value={u.id}>{u.name} ({u.email})</option>)}
        </select>
        <small className="hint">Akun biasa melihat perangkatnya sendiri dan perangkat milik admin. Admin melihat semua.</small></label>}
      <button className="btn btn-primary" disabled={busy}><Plus size={16}/> Daftarkan</button>
    </form>
    <section className="panel gap-top">
      {list.data && list.data.length === 0 ? <Empty title="Belum ada perangkat" text="Daftarkan perangkat dengan formulir di atas."/> :
        <div className="table-wrap"><table className="table"><thead><tr><th>Nama</th><th>Kode</th><th>Pemilik</th><th>Dibuat</th><th/></tr></thead><tbody>
          {(list.data || []).map(d => {
            const isEditing = editing?.id === d.id;
            const canDelete = admin || d.user_id === user.id;
            return <tr key={d.id}>
              <td>{isEditing
                ? <span className="inline-edit"><input className="input input-sm" autoFocus value={editing.name} maxLength={120}
                    onChange={e => setEditing({ id: d.id, name: e.target.value })}
                    onKeyDown={e => { if (e.key === 'Enter') saveName(); if (e.key === 'Escape') setEditing(null); }}/>
                  <button className="icon-btn" title="Simpan nama" onClick={saveName}><Check size={17}/></button>
                  <button className="icon-btn" title="Batal" onClick={() => setEditing(null)}><X size={17}/></button></span>
                : <>{d.device_name} <button className="icon-btn" title="Ganti nama" onClick={() => setEditing({ id: d.id, name: d.device_name })}><Pencil size={15}/></button></>}</td>
              <td><code>{d.device_code}</code></td>
              <td>{admin
                ? <select className="input input-sm" value={d.user_id} onChange={e => changeOwner(d, e.target.value)}>
                    {(users.data || []).map(u => <option key={u.id} value={u.id}>{u.name}</option>)}</select>
                : <>{d.user?.name || '—'}{d.user_id !== user.id && <span className="tag tag-ok role-tag" title="Milik admin, bisa kamu pantau dan kendalikan">Bersama</span>}</>}</td>
              <td>{new Date(d.created_at).toLocaleDateString('id-ID')}</td>
              <td className="right">{canDelete
                ? <button className="icon-btn" title="Hapus" onClick={() => remove(d)}><Trash2 size={17}/></button>
                : <span className="hint" title="Hanya pemilik atau admin yang bisa menghapus">—</span>}</td></tr>;
          })}
        </tbody></table></div>}
    </section>
  </div>;
}
