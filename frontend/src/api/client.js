import axios from 'axios';

export const TOKEN_KEY = 'infuseshub_token';

// Satu-satunya API yang dipakai browser (server Go). Nama `laravel` dipertahankan agar semua halaman tak perlu diubah.
export const laravel = axios.create({
  baseURL: '/api',
  headers: { Accept: 'application/json' },
});

laravel.interceptors.request.use(config => {
  const token = localStorage.getItem(TOKEN_KEY);
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});

laravel.interceptors.response.use(
  res => res,
  err => {
    // Token kedaluwarsa/dicabut: kembali ke halaman login (bukan untuk login yang gagal).
    if (err.response?.status === 401 && !err.config?.url?.includes('/login')) {
      localStorage.removeItem(TOKEN_KEY);
      window.dispatchEvent(new Event('infuseshub:logout'));
    }
    return Promise.reject(err);
  }
);

export const errorText = (e, fallback = 'Terjadi kesalahan.') => {
  const d = e?.response?.data;
  if (d?.errors) return Object.values(d.errors).flat().join(' ');
  return d?.message || fallback;
};
