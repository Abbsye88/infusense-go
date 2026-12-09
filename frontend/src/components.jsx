import { NavLink, useLocation } from 'react-router-dom';
import { Activity, ChevronDown, Droplets, LayoutDashboard, LogOut, Menu, Monitor, Scale, SlidersHorizontal, Users } from 'lucide-react';

const baseNav = [
  { to: '/', label: 'Ringkasan', icon: LayoutDashboard },
  { to: '/monitoring', label: 'Monitoring & kendali', icon: SlidersHorizontal },
  { to: '/devices', label: 'Perangkat', icon: Monitor },
  { to: '/calibration', label: 'Kalibrasi load cell', icon: Scale },
  { to: '/sessions', label: 'Sesi infus', icon: Droplets },
];
// Menu khusus admin (halaman ini juga dijaga di App.jsx dan di API).
const adminNav = [
  { to: '/users', label: 'Akun pengguna', icon: Users },
];

export const isAdmin = user => user?.role === 'admin';

const initials = name => (name || '?').split(/\s+/).map(w => w[0]).slice(0, 2).join('').toUpperCase();

export function Sidebar({ open, setOpen, user, onLogout }) {
  const link = n => <NavLink key={n.to} to={n.to} end={n.to === '/'} onClick={() => setOpen(false)}
    className={({ isActive }) => `nav-link ${isActive ? 'active' : ''}`}><n.icon size={18}/><span>{n.label}</span></NavLink>;
  return <aside className={`sidebar ${open ? 'sidebar-open' : ''}`}>
    <div className="brand"><div className="brand-mark"><Activity size={20}/></div><div><b>InfusesHub</b><small>IOT MONITORING</small></div></div>
    <div className="nav-label">MENU</div>
    <nav>{baseNav.map(link)}</nav>
    {isAdmin(user) && <><div className="nav-label lower">ADMIN</div><nav>{adminNav.map(link)}</nav></>}
    <div className="sidebar-bottom">
      <div className="user-row"><div className="avatar">{initials(user.name)}</div>
        <div className="user-meta"><b>{user.name}{isAdmin(user) && <span className="tag tag-ok role-tag">Admin</span>}</b><small>{user.email}</small></div>
        <button className="icon-btn" title="Keluar" onClick={onLogout}><LogOut size={18}/></button></div>
    </div>
  </aside>;
}

export function Header({ setOpen, user }) {
  const { pathname } = useLocation();
  const current = [...baseNav, ...(isAdmin(user) ? adminNav : [])].find(n => n.to === pathname) || baseNav[0];
  return <header className="topbar">
    <button className="icon-btn mobile-menu" onClick={() => setOpen(v => !v)}><Menu size={19}/></button>
    <div className="crumb">Workspace <span>/</span> <b>{current.label}</b></div>
  </header>;
}

export function StatCard({ label, value, unit, caption, icon: Icon, tone = 'blue', tag }) {
  return <div className="stat-card"><div className="stat-top"><span>{label}</span><div className={`stat-icon ${tone}`}><Icon size={18}/></div></div>
    <div className="stat-value">{value}<small>{unit}</small></div>
    <div className="stat-bottom"><span>{caption}</span>{tag && <span className="positive">{tag}</span>}</div></div>;
}

// Keadaan LED + buzzer di alat, sesuai laporan firmware ("led" dan "buzzer").
// led kosong = firmware lama yang belum melaporkan indikator: tampil "—", bukan dianggap mati.
const LED_TAG = { hijau: ['tag-ok', 'LED hijau'], kuning: ['tag-warn', 'LED kuning'], merah: ['tag-bad', 'LED merah'], off: ['', 'LED mati'] };
export function IndicatorBadge({ led, buzzer }) {
  if (!led) return <span className="status-muted">—</span>;
  const [cls, text] = LED_TAG[led] || ['', led];
  return <span className="indicator-badges">
    <span className={`tag ${cls}`}><i className={`led-dot led-${led}`}/>{text}</span>
    {buzzer && <span className="tag tag-bad">Buzzer bunyi</span>}
  </span>;
}

// Pemilih perangkat untuk Ringkasan & Monitoring. Disembunyikan bila hanya ada satu perangkat.
// Perangkat yang sedang punya sesi aktif diberi penanda; admin juga melihat nama pemilik
// bila perangkat berasal dari lebih dari satu akun.
export function DeviceSwitcher({ devices, device, activeIds, onPick }) {
  if (!devices || devices.length < 2) return null;
  const multiOwner = new Set(devices.map(d => d.user_id)).size > 1;
  return <label className="device-switch"><Monitor size={15}/>
    <select className="input input-sm" aria-label="Pilih perangkat" value={device?.id ?? ''} onChange={e => onPick(Number(e.target.value))}>
      {devices.map(d => <option key={d.id} value={d.id}>
        {d.device_name} ({d.device_code}){multiOwner && d.user?.name ? ` · ${d.user.name}` : ''}{activeIds?.has(d.id) ? ' · ● sesi aktif' : ''}
      </option>)}
    </select></label>;
}

export function ConnectionPill({ state, label }) {
  return <span className={`connection-pill ${state}`}><i/>{label}</span>;
}

export function Notice({ kind = 'info', children }) {
  if (!children) return null;
  return <div className={`notice notice-${kind}`}>{children}</div>;
}

export function Empty({ icon: Icon = Monitor, title, text, children }) {
  return <div className="panel empty-state"><div className="empty-icon"><Icon size={26}/></div><h3>{title}</h3><p>{text}</p>{children}</div>;
}

export const Chevron = ChevronDown;
