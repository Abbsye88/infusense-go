import { useEffect, useState } from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { laravel, TOKEN_KEY } from './api/client';
import { Header, Sidebar, isAdmin } from './components';
import Login from './pages/Login';
import Dashboard from './pages/Dashboard';
import Monitoring from './pages/Monitoring';
import Devices from './pages/Devices';
import Sessions from './pages/Sessions';
import Calibration from './pages/Calibration';
import Users from './pages/Users';

export default function App() {
  const [user, setUser] = useState(null);
  const [ready, setReady] = useState(false);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const onLogout = () => setUser(null);
    window.addEventListener('infuseshub:logout', onLogout);
    if (localStorage.getItem(TOKEN_KEY)) {
      laravel.get('/user').then(r => setUser(r.data)).catch(() => localStorage.removeItem(TOKEN_KEY)).finally(() => setReady(true));
    } else setReady(true);
    return () => window.removeEventListener('infuseshub:logout', onLogout);
  }, []);

  async function logout() {
    try { await laravel.post('/logout'); } catch { /* token mungkin sudah tidak berlaku */ }
    localStorage.removeItem(TOKEN_KEY);
    setUser(null);
  }

  if (!ready) return null;
  if (!user) return <Login onLogin={setUser} />;

  return <div className="app-shell">
    <Sidebar open={open} setOpen={setOpen} user={user} onLogout={logout} />
    <main className="main-area">
      <Header setOpen={setOpen} user={user} />
      <Routes>
        <Route path="/" element={<Dashboard user={user} />} />
        <Route path="/monitoring" element={<Monitoring />} />
        <Route path="/devices" element={<Devices user={user} />} />
        <Route path="/sessions" element={<Sessions />} />
        <Route path="/calibration" element={<Calibration />} />
        <Route path="/users" element={isAdmin(user) ? <Users me={user} /> : <Navigate to="/" replace />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </main>
  </div>;
}
