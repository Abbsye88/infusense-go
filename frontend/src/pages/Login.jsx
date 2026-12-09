import { useEffect, useState } from 'react';
import { Activity } from 'lucide-react';
import { laravel, TOKEN_KEY, errorText } from '../api/client';
import { Notice } from '../components';

export default function Login({ onLogin }) {
  const [mode, setMode] = useState('login');
  const [form, setForm] = useState({ name: '', email: '', password: '' });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [canRegister, setCanRegister] = useState(false);
  useEffect(() => { laravel.get('/registration').then(r => setCanRegister(!!r.data.open)).catch(() => setCanRegister(false)); }, []);
  const set = k => e => setForm(f => ({ ...f, [k]: e.target.value }));

  async function submit(e) {
    e.preventDefault();
    setBusy(true); setError('');
    try {
      const body = mode === 'login' ? { email: form.email, password: form.password } : form;
      const { data } = await laravel.post(mode === 'login' ? '/login' : '/register', body);
      localStorage.setItem(TOKEN_KEY, data.token);
      onLogin(data.user);
    } catch (err) {
      setError(errorText(err, 'Tidak bisa terhubung ke server.'));
    } finally { setBusy(false); }
  }

  return <div className="auth-page"><form className="panel auth-card" onSubmit={submit}>
    <div className="brand"><div className="brand-mark"><Activity size={20}/></div><div><b>InfusesHub</b><small>IOT MONITORING</small></div></div>
    <h2>{mode === 'login' ? 'Masuk' : 'Buat akun'}</h2>
    {mode === 'register' && <label className="field"><span>Nama</span><input className="input" value={form.name} onChange={set('name')} required maxLength={120}/></label>}
    <label className="field"><span>Email</span><input className="input" type="email" value={form.email} onChange={set('email')} required autoComplete="username"/></label>
    <label className="field"><span>Password</span><input className="input" type="password" value={form.password} onChange={set('password')} required minLength={mode === 'register' ? 8 : undefined} autoComplete={mode === 'login' ? 'current-password' : 'new-password'}/></label>
    <Notice kind="error">{error}</Notice>
    <button className="btn btn-primary btn-block" disabled={busy}>{busy ? 'Memproses…' : mode === 'login' ? 'Masuk' : 'Daftar'}</button>
    {canRegister && <button type="button" className="text-btn auth-switch" onClick={() => { setMode(m => m === 'login' ? 'register' : 'login'); setError(''); }}>
      {mode === 'login' ? 'Belum punya akun? Daftar' : 'Sudah punya akun? Masuk'}</button>}
    <p className="auth-note">Prototipe akademik. Bukan untuk pasien atau pengendalian infus klinis.</p>
  </form></div>;
}
