import { useState } from 'react';
import { KeyRound, Plus, Shuffle, Trash2 } from 'lucide-react';
import { laravel, errorText } from '../api/client';
import { Notice } from '../components';
import { usePoll } from '../live';

// 12 karakter acak tanpa huruf/angka yang mudah tertukar (0/O, 1/l/I).
const randomPassword = () => {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789';
  const bytes = new Uint32Array(12);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, n => chars[n % chars.length]).join('');
};

export default function Users({ me }) {
  const list = usePoll(() => laravel.get('/users').then(r => r.data), 15000);
  const [form, setForm] = useState({ name: '', email: '', password: '', role: 'user' });
  const [reset, setReset] = useState(null); // { id, name, password }
  const [msg, setMsg] = useState(null);
  const [busy, setBusy] = useState(false);
  const set = k => e => setForm(f => ({ ...f, [k]: e.target.value }));

  async function add(e) {
    e.preventDefault(); setBusy(true); setMsg(null);
    try {
      await laravel.post('/users', form);
      setMsg({ kind: 'success', text: `Akun ${form.email} dibuat. Berikan password-nya langsung kepada pemiliknya; password tidak ditampilkan lagi.` });
      setForm({ name: '', email: '', password: '', role: 'user' }); list.reload();
    } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
    finally { setBusy(false); }
  }

  async function toggleRole(u) {
    const role = u.role === 'admin' ? 'user' : 'admin';
    if (!window.confirm(`Ubah ${u.name} menjadi ${role === 'admin' ? 'ADMIN' : 'akun biasa'}?`)) return;
    setMsg(null);
    try { await laravel.patch(`/users/${u.id}`, { role }); list.reload(); }
    catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
  }

  async function submitReset(e) {
    e.preventDefault(); setBusy(true); setMsg(null);
    try {
      await laravel.patch(`/users/${reset.id}`, { password: reset.password });
      setMsg({ kind: 'success', text: `Password ${reset.name} diganti dan semua sesi login lamanya dicabut. Berikan password baru kepada pemiliknya.` });
      setReset(null);
    } catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
    finally { setBusy(false); }
  }

  async function remove(u) {
    if (!window.confirm(`Hapus akun ${u.name} (${u.email})? Tindakan ini tidak bisa dibatalkan.`)) return;
    setMsg(null);
    try { await laravel.delete(`/users/${u.id}`); list.reload(); }
    catch (err) { setMsg({ kind: 'error', text: errorText(err) }); }
  }

  return <div className="page">
    <div className="page-heading"><div><div className="eyebrow">ADMIN</div><h1>Akun pengguna</h1>
      <p>Buat akun untuk anggota tim. Pendaftaran publik tetap tertutup; hanya admin yang bisa menambah akun.</p></div></div>
    <Notice kind={msg?.kind}>{msg?.text}</Notice>

    <form className="panel form-row" onSubmit={add}>
      <label className="field"><span>Nama</span><input className="input" value={form.name} onChange={set('name')} required maxLength={120}/></label>
      <label className="field"><span>Email</span><input className="input" type="email" value={form.email} onChange={set('email')} required autoComplete="off"/></label>
      <label className="field"><span>Password awal</span>
        <div className="row"><input className="input" value={form.password} onChange={set('password')} required minLength={8} autoComplete="off" placeholder="min. 8 karakter"/>
          <button type="button" className="btn btn-ghost" title="Buat password acak" onClick={() => setForm(f => ({ ...f, password: randomPassword() }))}><Shuffle size={15}/></button></div>
        <small className="hint">Disalin/dicatat sebelum disimpan. Setelah dibuat tidak bisa dilihat lagi.</small></label>
      <label className="field"><span>Peran</span><select className="input" value={form.role} onChange={set('role')}>
        <option value="user">Akun biasa</option><option value="admin">Admin</option></select></label>
      <button className="btn btn-primary" disabled={busy}><Plus size={16}/> Buat akun</button>
    </form>

    {reset && <form className="panel form-row gap-top" onSubmit={submitReset}>
      <label className="field"><span>Password baru untuk {reset.name}</span>
        <div className="row"><input className="input" value={reset.password} onChange={e => setReset(r => ({ ...r, password: e.target.value }))} required minLength={8} autoComplete="off" autoFocus/>
          <button type="button" className="btn btn-ghost" title="Buat password acak" onClick={() => setReset(r => ({ ...r, password: randomPassword() }))}><Shuffle size={15}/></button></div></label>
      <button className="btn btn-primary" disabled={busy}>Simpan password</button>
      <button type="button" className="btn btn-ghost" onClick={() => setReset(null)}>Batal</button>
    </form>}

    <section className="panel gap-top">
      <div className="table-wrap"><table className="table"><thead><tr><th>Nama</th><th>Email</th><th>Peran</th><th>Perangkat</th><th>Dibuat</th><th/></tr></thead><tbody>
        {(list.data || []).map(u => <tr key={u.id}>
          <td>{u.name}{u.id === me.id && <span className="tag role-tag">Kamu</span>}</td>
          <td>{u.email}</td>
          <td><span className={`tag ${u.role === 'admin' ? 'tag-ok' : ''}`}>{u.role === 'admin' ? 'Admin' : 'Akun biasa'}</span></td>
          <td>{u.devices_count}</td>
          <td>{new Date(u.created_at).toLocaleDateString('id-ID')}</td>
          <td className="right">
            <button className="btn btn-ghost" disabled={u.id === me.id} onClick={() => toggleRole(u)}>{u.role === 'admin' ? 'Jadikan akun biasa' : 'Jadikan admin'}</button>{' '}
            <button className="icon-btn inline-btn" title="Reset password" onClick={() => setReset({ id: u.id, name: u.name, password: '' })}><KeyRound size={17}/></button>
            <button className="icon-btn inline-btn" title={u.id === me.id ? 'Tidak bisa menghapus akunmu sendiri' : 'Hapus akun'} disabled={u.id === me.id} onClick={() => remove(u)}><Trash2 size={17}/></button>
          </td></tr>)}
      </tbody></table></div>
    </section>
  </div>;
}
