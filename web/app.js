(() => {
'use strict';

/* =====================================================================
   1. CONSTANTS & SMALL HELPERS
   ===================================================================== */
const FORMATS = { mp3: 'mp3', wav: 'wav', ogg: 'ogg', oga: 'ogg', flac: 'flac' };
const WEATHER_KINDS = ['sunny', 'rainy', 'snowy'];
const FADE_MS = 1800;
const WEATHER_REFRESH_MS = 15 * 60 * 1000;
const SETTINGS_KEY = 'acwp.settings.v1';
const IS_IOS = /iP(hone|ad|od)/.test(navigator.userAgent) ||
  (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);

const $ = (sel) => document.querySelector(sel);
const el = (tag, props = {}, ...kids) => {
  const n = document.createElement(tag);
  Object.assign(n, props);
  kids.forEach(k => n.append(k));
  return n;
};
const cap = (s) => s ? s[0].toUpperCase() + s.slice(1) : s;
const fmtTime = (sec) => {
  if (!isFinite(sec) || sec < 0) sec = 0;
  const m = Math.floor(sec / 60), s = Math.floor(sec % 60);
  return `${m}:${String(s).padStart(2, '0')}`;
};
const fmtHour = (h) => `${h % 12 === 0 ? 12 : h % 12} ${h < 12 ? 'AM' : 'PM'}`;
const debounce = (fn, ms) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };

const ICONS = {
  play: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5.5v13a1 1 0 0 0 1.5.86l10.5-6.5a1 1 0 0 0 0-1.72L9.5 4.64A1 1 0 0 0 8 5.5z"/></svg>',
  pause: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="5" width="4.2" height="14" rx="1.6"/><rect x="13.8" y="5" width="4.2" height="14" rx="1.6"/></svg>',
  prev: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M18 6.3v11.4a1 1 0 0 1-1.55.83L8.6 13.3a1.5 1.5 0 0 1 0-2.6l7.85-5.23A1 1 0 0 1 18 6.3z"/><rect x="5" y="5.5" width="2.6" height="13" rx="1.2"/></svg>',
  next: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M6 6.3v11.4a1 1 0 0 0 1.55.83l7.85-5.23a1.5 1.5 0 0 0 0-2.6L7.55 5.47A1 1 0 0 0 6 6.3z"/><rect x="16.4" y="5.5" width="2.6" height="13" rx="1.2"/></svg>',
  vol: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z" fill="currentColor"/><path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11"/></svg>',
  mute: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z" fill="currentColor"/><path d="M16 9.5l5 5M21 9.5l-5 5"/></svg>',
  shuffle: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7h3.5c3 0 4.5 10 8 10H21M3 17h3.5c1.4 0 2.4-2 3.3-4.2M14.5 7H21M18 4l3 3-3 3M18 14l3 3-3 3"/></svg>',
  repeat: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 11V9a3 3 0 0 1 3-3h13M17 3l3 3-3 3M20 13v2a3 3 0 0 1-3 3H4M7 21l-3-3 3-3"/></svg>',
  repeatOne: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 11V9a3 3 0 0 1 3-3h13M17 3l3 3-3 3M20 13v2a3 3 0 0 1-3 3H4M7 21l-3-3 3-3"/><path d="M11.5 10.5l1.5-1v5" stroke-width="2"/></svg>',
  x: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>',
  grip: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="9" cy="6" r="1.7"/><circle cx="15" cy="6" r="1.7"/><circle cx="9" cy="12" r="1.7"/><circle cx="15" cy="12" r="1.7"/><circle cx="9" cy="18" r="1.7"/><circle cx="15" cy="18" r="1.7"/></svg>',
};

// Weather icons (inline SVG, Animal-Crossing-ish soft colours)
const WICONS = {
  sun: '<svg viewBox="0 0 48 48"><g stroke="#F6C945" stroke-width="3.5" stroke-linecap="round"><path d="M24 4v5M24 39v5M4 24h5M39 24h5M9.9 9.9l3.5 3.5M34.6 34.6l3.5 3.5M9.9 38.1l3.5-3.5M34.6 13.4l3.5-3.5"/></g><circle cx="24" cy="24" r="10" fill="#F6C945"/></svg>',
  moon: '<svg viewBox="0 0 48 48"><path d="M30 6a18 18 0 1 0 12 28A15 15 0 0 1 30 6z" fill="#F6D774"/><circle cx="12" cy="10" r="1.6" fill="#F6D774"/><circle cx="40" cy="14" r="1.2" fill="#F6D774"/></svg>',
  partly: '<svg viewBox="0 0 48 48"><circle cx="18" cy="18" r="9" fill="#F6C945"/><path d="M15 40h20a8 8 0 0 0 0-16 11 11 0 0 0-21 3 6.5 6.5 0 0 0 1 13z" fill="#fff" stroke="#BFD9E6" stroke-width="2"/></svg>',
  cloud: '<svg viewBox="0 0 48 48"><path d="M13 38h22a9 9 0 0 0 0-18 12 12 0 0 0-23 3.5A7.3 7.3 0 0 0 13 38z" fill="#fff" stroke="#B5CAD6" stroke-width="2.2"/></svg>',
  rain: '<svg viewBox="0 0 48 48"><path d="M13 30h22a8 8 0 0 0 0-16 11 11 0 0 0-21 3 6.5 6.5 0 0 0-1 13z" fill="#fff" stroke="#A7BCCB" stroke-width="2.2"/><g stroke="#3FA5CF" stroke-width="3" stroke-linecap="round"><path d="M16 35l-2 5M24 35l-2 5M32 35l-2 5"/></g></svg>',
  snow: '<svg viewBox="0 0 48 48"><path d="M13 30h22a8 8 0 0 0 0-16 11 11 0 0 0-21 3 6.5 6.5 0 0 0-1 13z" fill="#fff" stroke="#B5CAD6" stroke-width="2.2"/><g fill="#7CCBEB"><circle cx="16" cy="37" r="2.4"/><circle cx="24" cy="41" r="2.4"/><circle cx="32" cy="37" r="2.4"/></g></svg>',
  storm: '<svg viewBox="0 0 48 48"><path d="M13 28h22a8 8 0 0 0 0-16 11 11 0 0 0-21 3 6.5 6.5 0 0 0-1 13z" fill="#E9EEF2" stroke="#8FA4B3" stroke-width="2.2"/><path d="M25 28l-5 9h6l-3 8 9-11h-6l3-6z" fill="#F6C945"/></svg>',
  fog: '<svg viewBox="0 0 48 48"><g stroke="#A7BCCB" stroke-width="3.2" stroke-linecap="round"><path d="M8 18h28M12 25h30M6 32h26M14 39h22"/></g></svg>',
};

/* =====================================================================
   2. STATE (kept in memory) + DEVICE SETTINGS (localStorage, try/catch)
      Songs, song tags, playlist order and the location live on the
      server and are shared by every device. Volume, mode and the last
      song are per device.
   ===================================================================== */
const state = {
  tracks: [],            // from the server + { broken, error } kept in the page
  currentId: null,
  howl: null,
  playing: false,
  wantPlay: false,       // user intends music to be playing (used to auto-skip broken files)
  volume: 0.7,
  muted: false,
  shuffle: false,
  repeat: 'all',         // 'off' | 'all' | 'one'
  mode: 'auto',          // 'auto' (hourly + weather) | 'playlist'
  location: null,        // { lat, lon, name } (shared, saved on the server)
  weather: null,         // { code, temp, unit, isDay, kind, desc, icon }
  weatherOverride: '',   // '' (live) | 'sunny' | 'rainy' | 'snowy'
  contextKey: '',
  autoPickIndex: 0,
  history: [],
  lastTrackId: null,
  lastPosition: 0,
  editingId: null,
  online: true,          // false when the server can't be reached
  folder: { available: false, scanning: false, count: 0, truncated: false, error: '' },
  uploads: { enabled: true, maxBytes: 0 },
  uploading: false,
};

function loadSettings() {
  try {
    const raw = localStorage.getItem(SETTINGS_KEY);
    if (!raw) return {};
    const s = JSON.parse(raw);
    if (typeof s.volume === 'number') state.volume = Math.min(1, Math.max(0, s.volume));
    state.muted = !!s.muted;
    state.shuffle = !!s.shuffle;
    if (['off', 'all', 'one'].includes(s.repeat)) state.repeat = s.repeat;
    if (['auto', 'playlist'].includes(s.mode)) state.mode = s.mode;
    if (['', ...WEATHER_KINDS].includes(s.weatherOverride)) state.weatherOverride = s.weatherOverride;
    state.lastTrackId = s.lastTrackId || null;
    state.lastPosition = +s.lastPosition || 0;
    return s;
  } catch (e) {
    console.warn('Could not read saved settings', e);
    return {};
  }
}

function saveSettings() {
  try {
    const pos = state.howl ? (+state.howl.seek() || 0) : state.lastPosition;
    localStorage.setItem(SETTINGS_KEY, JSON.stringify({
      volume: state.volume, muted: state.muted, shuffle: state.shuffle, repeat: state.repeat,
      mode: state.mode, weatherOverride: state.weatherOverride,
      lastTrackId: state.currentId, lastPosition: pos,
    }));
  } catch (e) {
    // Private mode / storage full: the app keeps working from memory.
  }
}
const saveSoon = debounce(saveSettings, 400);

/* =====================================================================
   3. SERVER API (relative URLs, so the app also works behind a
      reverse proxy on a sub-path)
   ===================================================================== */
class ApiError extends Error {
  constructor(message, status) { super(message); this.status = status; }
}

async function api(path, { method = 'GET', body, signal } = {}) {
  const opts = { method, signal, cache: 'no-store', headers: {} };
  if (body !== undefined) { opts.headers['Content-Type'] = 'application/json'; opts.body = JSON.stringify(body); }
  let res;
  try {
    res = await fetch('api/' + path, opts);
  } catch (e) {
    throw new ApiError('Can’t reach the player’s server. Is it running?', 0);
  }
  if (!res.ok) {
    let msg = '';
    try { msg = (await res.json()).error; } catch (e) {}
    throw new ApiError(msg || `The server answered ${res.status}`, res.status);
  }
  return res.status === 204 ? null : res.json();
}

// Upload one file with progress (fetch can't report upload progress).
function uploadFile(file, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', 'api/tracks');
    xhr.responseType = 'json';
    xhr.upload.onprogress = (e) => { if (e.lengthComputable) onProgress(e.loaded / e.total); };
    xhr.onload = () => {
      const data = xhr.response || {};
      if (xhr.status >= 200 && xhr.status < 300) resolve(data);
      else reject(new ApiError(data.error || `The server answered ${xhr.status}`, xhr.status));
    };
    xhr.onerror = () => reject(new ApiError('The upload was interrupted. Check the connection to the server.', 0));
    const fd = new FormData();
    fd.append('files', file, file.name);
    xhr.send(fd);
  });
}

const cleanName = (name) => name.replace(/\.[^.]+$/, '').replace(/[_]+/g, ' ').trim();

/* =====================================================================
   6. GENERATED PLACEHOLDER ART (canvas) based on hour + weather
   ===================================================================== */
const artCache = new Map();
function mulberry32(a) {
  return () => { a |= 0; a = (a + 0x6D2B79F5) | 0; let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
}
function phaseOf(h) { return h < 5 || h >= 20 ? 'night' : h < 8 ? 'dawn' : h < 17 ? 'day' : 'dusk'; }

function placeholderArt(hour, weather, size = 512) {
  const key = `${hour}|${weather}|${size}`;
  if (artCache.has(key)) return artCache.get(key);
  const c = document.createElement('canvas');
  c.width = c.height = size;
  const g = c.getContext('2d');
  const S = size / 100; // draw on a 100x100 grid
  const phase = phaseOf(hour);
  const wet = weather === 'rainy', snowy = weather === 'snowy';
  const rnd = mulberry32(hour * 31 + (wet ? 7 : snowy ? 13 : 1));

  const skies = {
    day:   wet ? ['#9FB7C6', '#DCE6EC'] : snowy ? ['#B9D7E8', '#F1F7FB'] : ['#7CCBEB', '#DDF3FB'],
    dawn:  wet ? ['#B6A9B5', '#E6DCDD'] : ['#F7B99A', '#FDECCB'],
    dusk:  wet ? ['#9C93A8', '#D8C8C4'] : ['#F29F7A', '#F8D7A4'],
    night: wet ? ['#273149', '#46506B'] : ['#2C3A68', '#5B6BA0'],
  }[phase];
  const sky = g.createLinearGradient(0, 0, 0, size);
  sky.addColorStop(0, skies[0]); sky.addColorStop(1, skies[1]);
  g.fillStyle = sky; g.fillRect(0, 0, size, size);

  const circle = (x, y, r, col) => { g.fillStyle = col; g.beginPath(); g.arc(x * S, y * S, r * S, 0, Math.PI * 2); g.fill(); };

  // Stars + moon at night, sun otherwise (hidden behind clouds when wet)
  if (phase === 'night') {
    if (!wet) for (let i = 0; i < 26; i++) circle(rnd() * 100, rnd() * 55, rnd() * .5 + .3, 'rgba(255,248,214,.9)');
    if (!wet) {
      // Crescent moon: draw on its own canvas and cut out a bite so the sky shows through
      const m = document.createElement('canvas'); m.width = m.height = size;
      const mg = m.getContext('2d');
      mg.fillStyle = '#F6E7A6'; mg.beginPath(); mg.arc(74 * S, 22 * S, 10 * S, 0, Math.PI * 2); mg.fill();
      mg.globalCompositeOperation = 'destination-out';
      mg.beginPath(); mg.arc(79 * S, 18 * S, 9 * S, 0, Math.PI * 2); mg.fill();
      g.drawImage(m, 0, 0);
    }
  } else if (!wet) {
    const sy = phase === 'day' ? 22 : 44;
    circle(74, sy, 14, 'rgba(255,236,160,.45)');
    circle(74, sy, 10, phase === 'day' ? '#FFD84D' : '#FFC27A');
  }

  // Clouds
  const cloud = (x, y, s, col) => { circle(x, y, 6 * s, col); circle(x + 7 * s, y - 3 * s, 7 * s, col); circle(x + 14 * s, y, 6 * s, col); g.fillRect((x) * S, y * S, 14 * s * S, 6 * s * S); };
  const cloudCol = phase === 'night' ? '#56638F' : wet ? '#ECF1F5' : '#FFFFFF'; // opaque so overlapping puffs blend cleanly
  if (wet || snowy) { cloud(8, 20, 1.3, cloudCol); cloud(50, 14, 1.6, cloudCol); cloud(70, 30, 1.1, cloudCol); }
  else { cloud(10, 30, .9, cloudCol); cloud(42, 16, .7, cloudCol); }

  // Rolling hills
  const hillA = snowy ? '#F3F7FB' : phase === 'night' ? '#3E6A56' : wet ? '#7FAE7A' : '#8CCB7A';
  const hillB = snowy ? '#E1EAF3' : phase === 'night' ? '#33584A' : wet ? '#6A9A69' : '#6DB96A';
  g.fillStyle = hillA; g.beginPath(); g.ellipse(25 * S, 92 * S, 60 * S, 26 * S, 0, 0, Math.PI * 2); g.fill();
  g.fillStyle = hillB; g.beginPath(); g.ellipse(85 * S, 100 * S, 62 * S, 28 * S, 0, 0, Math.PI * 2); g.fill();

  // A round little tree
  g.fillStyle = phase === 'night' ? '#5B4632' : '#8B6A48';
  g.fillRect(29 * S, 60 * S, 4 * S, 12 * S);
  const leaf = phase === 'night' ? '#2F5A43' : wet ? '#4F9A5C' : '#4FAF62';
  circle(31, 56, 9, leaf); circle(25, 60, 6, leaf); circle(37, 60, 6, leaf);
  if (snowy) { circle(31, 50, 6, '#FFFFFF'); circle(26, 55, 3.5, '#FFFFFF'); circle(36, 55, 3.5, '#FFFFFF'); }
  if (!snowy && phase === 'day' && !wet) { circle(28, 55, 1.4, '#E9594E'); circle(34, 58, 1.4, '#E9594E'); circle(31, 61, 1.4, '#E9594E'); }

  // Rain / snow particles
  if (wet) {
    g.strokeStyle = phase === 'night' ? 'rgba(170,190,230,.7)' : 'rgba(255,255,255,.85)';
    g.lineWidth = .7 * S; g.lineCap = 'round';
    for (let i = 0; i < 46; i++) { const x = rnd() * 105, y = rnd() * 100; g.beginPath(); g.moveTo(x * S, y * S); g.lineTo((x - 1.6) * S, (y + 5) * S); g.stroke(); }
  }
  if (snowy) for (let i = 0; i < 60; i++) circle(rnd() * 100, rnd() * 100, rnd() * .9 + .5, 'rgba(255,255,255,.95)');

  // Hour badge
  g.fillStyle = 'rgba(255,255,255,.85)';
  const bw = 26, bh = 10;
  g.beginPath(); g.roundRect ? g.roundRect(6 * S, 6 * S, bw * S, bh * S, 5 * S) : g.rect(6 * S, 6 * S, bw * S, bh * S); g.fill();
  g.fillStyle = '#4A3B2C'; g.font = `800 ${5.2 * S}px ui-rounded, system-ui, sans-serif`; g.textAlign = 'center'; g.textBaseline = 'middle';
  g.fillText(fmtHour(hour), (6 + bw / 2) * S, (6 + bh / 2 + .3) * S);

  const url = c.toDataURL('image/png');
  artCache.set(key, url);
  return url;
}

/* =====================================================================
   7. WEATHER & LOCATION (looked up by the server on open-meteo.com)
   ===================================================================== */
const useFahrenheit = /^en-(US|LR)$|^my/.test(navigator.language || '');

async function fetchWeather() {
  if (!state.location) { renderWeather(); return; }
  const { lat, lon } = state.location;
  try {
    const w = await api(`weather?lat=${lat.toFixed(3)}&lon=${lon.toFixed(3)}&unit=${useFahrenheit ? 'f' : 'c'}`);
    state.weather = w;
  } catch (e) {
    console.warn('Weather fetch failed', e);
    if (!state.weather) toast('Couldn’t reach the weather service. Using sunny music for now.', 'error');
  }
  renderWeather();
  checkContext();
}

function weatherKind() { return state.weatherOverride || (state.weather && state.weather.kind) || 'sunny'; }

async function setLocation(loc) {
  state.location = loc;
  renderLocation();
  fetchWeather();
  try {
    const s = await api('settings', { method: 'PUT', body: { location: loc } });
    if (s.location) { state.location = s.location; renderLocation(); }
  } catch (e) {
    toast(`Couldn’t save the location for other devices: ${e.message}`, 'error');
  }
}

function useGeolocation() {
  const status = $('#locStatus');
  if (!('geolocation' in navigator)) { status.textContent = 'Location isn’t available in this browser. Try searching instead.'; return; }
  if (!window.isSecureContext) { status.textContent = 'Your browser only shares location on https or localhost. Please search for your town instead.'; return; }
  status.textContent = 'Finding you…';
  navigator.geolocation.getCurrentPosition(
    (pos) => { setLocation({ lat: pos.coords.latitude, lon: pos.coords.longitude, name: 'My location' }); status.textContent = ''; $('#locDialog').close(); toast('Location set. Fetching your weather…', 'ok'); },
    (err) => { status.textContent = err.code === 1 ? 'Permission denied. You can search for your town instead.' : 'Couldn’t get your location. Try searching instead.'; },
    { timeout: 12000, maximumAge: 3600000 }
  );
}

async function searchCity(q) {
  const list = $('#cityResults'), status = $('#locStatus');
  list.innerHTML = '';
  if (!q.trim()) return;
  status.textContent = 'Searching…';
  try {
    const data = await api(`geocode?q=${encodeURIComponent(q.trim())}`);
    const results = data.results || [];
    status.textContent = results.length ? '' : 'No places found. Try another spelling.';
    results.forEach(r => {
      const b = el('button', { type: 'button', textContent: r.label });
      b.addEventListener('click', () => { setLocation({ lat: r.lat, lon: r.lon, name: r.name }); $('#locDialog').close(); });
      list.append(el('li', {}, b));
    });
  } catch (e) {
    status.textContent = e.status === 400 ? e.message : 'Search failed. Check the server’s internet connection.';
  }
}

/* =====================================================================
   7b. LIBRARY: the server lists the music folder and the uploaded songs
       (with tags and album art already read) in playlist order.
   ===================================================================== */
const LIBRARY_REFRESH_MS = 5 * 60 * 1000;
let lastLibrary = 0, libraryTimer = 0, tagSignature = '';

const tagSig = () => state.tracks.map(t => `${t.id}:${t.hour}:${t.weather}:${t.broken}`).join('|');

function applyLibrary(data) {
  state.online = true;
  state.folder = data.folder;
  state.uploads = data.uploads;
  const old = new Map(state.tracks.map(t => [t.id, t]));
  const tracks = data.tracks.map((s) => {
    const t = Object.assign(old.get(s.id) || { broken: false, error: null }, s);
    if (!t.broken && !Howler.codecs(t.format)) { t.broken = true; t.error = `This browser can’t play .${t.format} files`; }
    return t;
  });
  const ids = new Set(tracks.map(t => t.id));
  if (state.currentId && !ids.has(state.currentId)) unloadCurrent();
  state.tracks = tracks;
  state.history = state.history.filter(id => ids.has(id));
  if (state.editingId && !ids.has(state.editingId)) state.editingId = null;

  renderFolderStatus();
  renderUploadUI();
  renderList();
  // Songs or their hours changed (here or on another device): re-check what should play.
  const sig = tagSig();
  if (sig !== tagSignature) {
    const first = !tagSignature;
    tagSignature = sig;
    if (!first && state.contextKey) checkContext(true);
  }
}

async function loadLibrary() {
  clearTimeout(libraryTimer);
  try {
    applyLibrary(await api('library'));
    lastLibrary = Date.now();
  } catch (e) {
    console.warn('Library load failed', e);
    if (state.online) toast(e.message, 'error');
    state.online = false;
    renderFolderStatus();
  }
  // Poll quickly while the server is still reading the music folder.
  libraryTimer = setTimeout(loadLibrary, state.folder.scanning || !state.online ? 3000 : LIBRARY_REFRESH_MS);
}

async function rescanLibrary() {
  state.folder.scanning = true;
  renderFolderStatus();
  try {
    const res = await api('library/rescan', { method: 'POST' });
    applyLibrary(res);
    lastLibrary = Date.now();
    const n = res.folder.count;
    const bits = [`${n} song${n === 1 ? '' : 's'}`];
    if (res.added) bits.push(`${res.added} new`);
    if (res.removed) bits.push(`${res.removed} removed`);
    toast(res.folder.available ? `Music folder: ${bits.join(', ')}` : (res.folder.error || 'No music folder is connected.'),
      res.folder.available ? 'ok' : 'error');
  } catch (e) {
    state.folder.scanning = false;
    renderFolderStatus();
    toast(e.message, 'error');
  }
}

let saveOrderTimer = 0;
function saveOrderSoon() {
  clearTimeout(saveOrderTimer);
  saveOrderTimer = setTimeout(() => {
    api('order', { method: 'PUT', body: { order: state.tracks.map(t => t.id) } })
      .catch(e => toast(`Couldn’t save the new order: ${e.message}`, 'error'));
  }, 500);
}

function renderFolderStatus() {
  const box = $('#folderStatus');
  const { available, scanning, count, truncated } = state.folder;
  box.hidden = state.online && !available && !scanning;
  $('#folderText').textContent = !state.online ? 'Server not reachable' :
    scanning ? 'Reading music folder…' :
    `Music folder · ${count} song${count === 1 ? '' : 's'}${truncated ? ' (limit reached)' : ''}`;
  $('#rescanBtn').disabled = scanning;
}

function renderUploadUI() {
  const on = state.uploads.enabled;
  $('#addBtn').hidden = !on;
  $('#addBtn2').hidden = !on;
  $('#addBtn').disabled = state.uploading;
}

/* =====================================================================
   8. CLOCK + HOURLY SCHEDULER
   ===================================================================== */
function tickClock() {
  const now = new Date();
  const h = now.getHours(), m = now.getMinutes();
  const h12 = h % 12 === 0 ? 12 : h % 12;
  $('#clockTime').innerHTML = `${h12}:${String(m).padStart(2, '0')}<span class="ampm">${h < 12 ? 'AM' : 'PM'}</span>`;
  $('#clockDate').textContent = now.toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' });
  checkContext();
}

function currentContext() { return { hour: new Date().getHours(), weather: weatherKind() }; }

// Called every second and after weather changes: switches songs on a new hour/weather.
function checkContext(force = false) {
  const ctx = currentContext();
  const key = `${ctx.hour}|${ctx.weather}`;
  if (key === state.contextKey && !force) return;
  const first = !state.contextKey;
  state.contextKey = key;
  if (!force) state.autoPickIndex = 0;
  if (first || state.mode !== 'auto' || !state.tracks.length) { renderNowPlaying(); return; }
  const pick = rankedCandidates(ctx)[0];
  if (!pick) return;
  if (pick.id !== state.currentId) {
    if (state.playing) loadTrack(pick.id, { autoplay: true, fade: true });
    else loadTrack(pick.id, { autoplay: false });
  } else {
    renderNowPlaying();
  }
}

/* =====================================================================
   9. TRACK SELECTION (hour + weather matching)
   ===================================================================== */
// Returns playable tracks best-first for the given hour/weather.
function rankedCandidates(ctx) {
  const ok = state.tracks.filter(t => !t.broken);
  const score = (t) => {
    if (t.hour != null && t.hour !== ctx.hour) return -100;       // song for another hour
    let s = t.hour === ctx.hour ? 10 : 0;                         // exact hour wins
    if (t.weather === ctx.weather) s += 5;                         // exact weather
    else if (t.weather == null) s += 3;                            // any-weather song
    else if (t.weather === 'sunny') s += 1;                        // sunny is the fallback version
    else s -= 4;                                                   // wrong bad-weather version
    return s;
  };
  const scored = ok.map((t, i) => ({ t, s: score(t), i }));
  let pool = scored.filter(x => x.s > -100);
  if (!pool.length) pool = scored;                                 // nothing fits: play anything
  pool.sort((a, b) => b.s - a.s || a.i - b.i);
  return pool.map(x => x.t);
}

function playlistNeighbour(dir) {
  const ok = state.tracks.filter(t => !t.broken);
  if (!ok.length) return null;
  if (state.shuffle && dir > 0) {
    if (ok.length === 1) return ok[0];
    const recent = new Set(state.history.slice(-Math.min(ok.length - 1, 8)));
    const fresh = ok.filter(t => t.id !== state.currentId && !recent.has(t.id));
    const pool = fresh.length ? fresh : ok.filter(t => t.id !== state.currentId);
    return pool[Math.floor(Math.random() * pool.length)];
  }
  const idx = ok.findIndex(t => t.id === state.currentId);
  let n = idx + dir;
  if (n >= ok.length) { if (state.repeat === 'off' && dir > 0) return null; n = 0; }
  if (n < 0) n = ok.length - 1;
  return ok[n];
}

/* =====================================================================
   10. AUDIO ENGINE (howler.js with HTML5 <audio> + Web Audio analyser)
   ===================================================================== */
let analyser = null, freqData = null;
let analyserAllowed = !IS_IOS; // iOS stops routed <audio> on lock screen, so skip it there
const sourceNodes = new WeakMap();

function hookAnalyser(howl) {
  if (!analyserAllowed || !window.Howler || !Howler.ctx) return;
  try {
    const sound = howl._sounds && howl._sounds[0];
    const node = sound && sound._node;
    if (!node || !(node instanceof HTMLMediaElement)) return;
    if (!analyser) {
      analyser = Howler.ctx.createAnalyser();
      analyser.fftSize = 128;
      analyser.smoothingTimeConstant = 0.82;
      analyser.connect(Howler.ctx.destination);
      freqData = new Uint8Array(analyser.frequencyBinCount);
    }
    if (!sourceNodes.has(node)) {
      const src = Howler.ctx.createMediaElementSource(node);
      src.connect(analyser);
      sourceNodes.set(node, src);
    }
    if (Howler.ctx.state === 'suspended') Howler.ctx.resume();
  } catch (e) {
    console.warn('Visualizer disabled:', e);
    analyserAllowed = false;
  }
}

function applyVolume() {
  Howler.volume(state.muted ? 0 : state.volume);
  const v = $('#volume');
  v.value = Math.round(state.volume * 100);
  v.style.setProperty('--pct', `${state.muted ? 0 : state.volume * 100}%`);
  $('#muteBtn').innerHTML = state.muted || state.volume === 0 ? ICONS.mute : ICONS.vol;
  $('#muteBtn').setAttribute('aria-label', state.muted ? 'Unmute' : 'Mute');
}

function shouldLoop() { return state.mode === 'auto' || state.repeat === 'one'; }

function loadTrack(id, { autoplay = false, fade = false, startAt = 0 } = {}) {
  const t = byId(id);
  if (!t) return;
  const old = state.howl;
  if (old) {
    if (fade && state.playing) {
      old.fade(old.volume(), 0, FADE_MS);
      setTimeout(() => { old.stop(); old.unload(); }, FADE_MS + 80);
    } else { old.stop(); old.unload(); }
  }
  if (state.currentId && state.currentId !== id) { state.history.push(state.currentId); state.history = state.history.slice(-50); }
  state.currentId = id;
  state.playing = false;

  const howl = new Howl({
    src: [t.url],
    format: [t.format],
    html5: true,
    preload: true,
    loop: shouldLoop(),
    volume: fade && autoplay ? 0 : 1,
    onload() { if (howl !== state.howl) return; renderProgress(true); updatePositionState(); },
    onloaderror(_, err) { if (howl === state.howl) handleTrackError(t, err); },
    onplayerror() {
      if (howl !== state.howl) return;
      // Usually autoplay was blocked: wait for the user's next tap.
      howl.once('unlock', () => howl.play());
    },
    onplay() { if (howl !== state.howl) return; state.playing = true; hookAnalyser(howl); syncPlayUI(); renderList(); },
    onpause() { if (howl !== state.howl) return; state.playing = false; syncPlayUI(); renderList(); saveSettings(); },
    onstop() { if (howl !== state.howl) return; state.playing = false; syncPlayUI(); },
    onend() { if (howl === state.howl && !howl.loop()) onTrackEnded(); },
  });
  state.howl = howl;
  hookAnalyser(howl);
  if (startAt > 0) howl.seek(startAt);
  if (autoplay) {
    state.wantPlay = true;
    howl.play();
    if (fade) howl.fade(0, 1, FADE_MS);
  }
  renderNowPlaying();
  renderList();
  updateMediaSession();
  saveSoon();
}

function handleTrackError(t, err) {
  t.broken = true;
  t.error = 'Can’t be played';
  const reason = err === 4 ? 'this browser can’t decode its format' : 'the file may be damaged';
  toast(`Couldn’t play “${t.title || t.name}” — ${reason}. Skipping it.`, 'error');
  state.playing = false;
  if (state.howl) { state.howl.unload(); state.howl = null; }
  renderList();
  const next = state.mode === 'auto' ? rankedCandidates(currentContext())[0] : playlistNeighbour(1);
  if (next && !next.broken) loadTrack(next.id, { autoplay: state.wantPlay });
  else { state.currentId = null; renderNowPlaying(); syncPlayUI(); toast('None of the songs could be played.', 'error'); }
}

function onTrackEnded() {
  const next = playlistNeighbour(1);
  if (next) loadTrack(next.id, { autoplay: true });
  else { state.playing = false; state.wantPlay = false; syncPlayUI(); }
}

// Start music when nothing is loaded yet
function startFresh() {
  let target = null;
  if (state.mode === 'auto') {
    const ranked = rankedCandidates(currentContext());
    target = ranked[state.autoPickIndex % Math.max(1, ranked.length)] || ranked[0];
  } else {
    target = byId(state.lastTrackId) || state.tracks.find(t => !t.broken);
  }
  if (target) loadTrack(target.id, { autoplay: true });
}

function togglePlay() {
  if (!state.tracks.length) {
    toast('Your playlist is empty. Add some music first!', 'error');
    $('#addBtn').animate([{ transform: 'scale(1)' }, { transform: 'scale(1.12)' }, { transform: 'scale(1)' }], { duration: 450 });
    return;
  }
  if (!state.tracks.some(t => !t.broken)) { toast('None of the songs in your list can be played.', 'error'); return; }
  try { if (Howler.ctx && Howler.ctx.state === 'suspended') Howler.ctx.resume(); } catch (e) {}
  if (!state.howl) { startFresh(); return; }
  if (state.howl.playing()) { state.wantPlay = false; state.howl.pause(); }
  else { state.wantPlay = true; state.howl.play(); }
}

function next() {
  if (!state.tracks.length) return togglePlay();
  let t;
  if (state.mode === 'auto') {
    const ranked = rankedCandidates(currentContext());
    if (!ranked.length) return;
    state.autoPickIndex = (ranked.findIndex(x => x.id === state.currentId) + 1) % ranked.length;
    t = ranked[state.autoPickIndex];
  } else {
    t = playlistNeighbour(1) || state.tracks.find(x => !x.broken);
  }
  if (t) loadTrack(t.id, { autoplay: state.playing || state.wantPlay });
}

function prev() {
  if (state.howl && (+state.howl.seek() || 0) > 3) { state.howl.seek(0); return; }
  let t = null;
  while (state.history.length && !t) { const id = state.history.pop(); const c = byId(id); if (c && !c.broken) t = c; }
  if (!t) t = state.mode === 'auto' ? null : playlistNeighbour(-1);
  if (t) {
    const wasPlaying = state.playing || state.wantPlay;
    const cur = state.currentId;
    loadTrack(t.id, { autoplay: wasPlaying });
    state.history = state.history.filter(x => x !== cur); // going back shouldn't add to history
  } else if (state.howl) state.howl.seek(0);
}

function setMode(mode) {
  state.mode = mode;
  state.autoPickIndex = 0;
  if (state.howl) state.howl.loop(shouldLoop());
  if (mode === 'auto' && state.tracks.length) {
    const best = rankedCandidates(currentContext())[0];
    if (best && best.id !== state.currentId) loadTrack(best.id, { autoplay: state.playing, fade: state.playing });
  }
  renderModes(); renderNowPlaying(); saveSoon();
}

/* =====================================================================
   11. MEDIA SESSION (OS media keys, lock screen, notification controls)
   ===================================================================== */
function updateMediaSession() {
  if (!('mediaSession' in navigator)) return;
  const t = byId(state.currentId);
  try {
    if (!t) { navigator.mediaSession.metadata = null; return; }
    const ctx = currentContext();
    const art = t.artUrl
      ? [{ src: t.artUrl, sizes: '512x512', type: t.artMime || 'image/jpeg' }]
      : [{ src: placeholderArt(t.hour ?? ctx.hour, t.weather || ctx.weather, 512), sizes: '512x512', type: 'image/png' }];
    navigator.mediaSession.metadata = new MediaMetadata({
      title: displayTitle(t), artist: t.artist || 'Weather Player', album: contextLabel(), artwork: art,
    });
  } catch (e) { /* older browsers */ }
}
function updatePositionState() {
  if (!('mediaSession' in navigator) || !state.howl) return;
  try {
    const d = state.howl.duration();
    if (d > 0) navigator.mediaSession.setPositionState({ duration: d, playbackRate: 1, position: Math.min(d, +state.howl.seek() || 0) });
  } catch (e) {}
}
function setupMediaSession() {
  if (!('mediaSession' in navigator)) return;
  const set = (a, fn) => { try { navigator.mediaSession.setActionHandler(a, fn); } catch (e) {} };
  set('play', () => { if (!state.howl || !state.howl.playing()) togglePlay(); });
  set('pause', () => { if (state.howl && state.howl.playing()) togglePlay(); });
  set('stop', () => { if (state.howl) { state.wantPlay = false; state.howl.stop(); } });
  set('nexttrack', next);
  set('previoustrack', prev);
  set('seekto', (d) => { if (state.howl && d.seekTime != null) { state.howl.seek(d.seekTime); updatePositionState(); } });
}

/* =====================================================================
   12. UI RENDERING
   ===================================================================== */
const byId = (id) => state.tracks.find(t => t.id === id);
const displayTitle = (t) => t.title || cleanName(t.name);
const tagLabel = (t) => (t.hour == null && !t.weather) ? 'Any time' :
  [t.hour != null ? fmtHour(t.hour) : 'Any hour', t.weather ? cap(t.weather) : null].filter(Boolean).join(' · ');
function contextLabel() { const c = currentContext(); return `${fmtHour(c.hour)} · ${cap(c.weather)}`; }

function renderWeather() {
  const w = state.weather;
  $('#weatherIcon').innerHTML = WICONS[w ? w.icon : 'partly'];
  $('#weatherTemp').textContent = w ? `${w.temp}${w.unit}` : '--';
  $('#weatherDesc').textContent = w ? w.desc : (state.location ? 'Loading…' : 'Set your location');
}
function renderLocation() { $('#locationName').textContent = state.location ? state.location.name : 'Set location'; }

let currentArtSrc = '';
function renderNowPlaying() {
  const t = byId(state.currentId);
  const ctx = currentContext();
  const art = $('#art');
  const src = t && t.artUrl ? t.artUrl : placeholderArt(t ? (t.hour ?? ctx.hour) : ctx.hour, t ? (t.weather || ctx.weather) : ctx.weather, 640);
  if (src !== currentArtSrc) {
    currentArtSrc = src;
    art.classList.add('fading');
    setTimeout(() => { art.src = src; art.onload = () => art.classList.remove('fading'); }, 180);
  }
  art.alt = t && t.artUrl ? `Album art for ${displayTitle(t)}` : `Illustration for ${contextLabel()}`;
  $('#trackTitle').textContent = t ? displayTitle(t) : (state.tracks.length ? 'Ready when you are' : 'Nothing playing yet');
  $('#trackArtist').textContent = t ? (t.artist || tagLabel(t)) : (state.tracks.length ? 'Press play to start' : 'Add some music to get started');

  const chip = $('#contextChip');
  chip.innerHTML = '';
  if (state.mode === 'auto' && state.tracks.length) {
    const exact = t && t.hour === ctx.hour;
    const c = el('span', { className: 'chip' + (t && (!exact || (t.weather && t.weather !== ctx.weather)) ? ' warn' : '') });
    c.textContent = !t ? `Hourly · ${contextLabel()}` :
      exact && t.weather && t.weather !== ctx.weather ? `♪ The ${fmtHour(ctx.hour)} song (no ${ctx.weather} version yet)` :
      exact ? `♪ The ${fmtHour(ctx.hour)} ${ctx.weather} song` :
      `No ${fmtHour(ctx.hour)} song yet — playing from your mix`;
    chip.append(c);
  } else if (state.mode === 'playlist' && t) {
    chip.append(el('span', { className: 'chip', textContent: 'Playlist mode' }));
  }
  renderProgress(true);
  syncPlayUI();
}

function syncPlayUI() {
  const playing = state.playing;
  const b = $('#playBtn');
  b.innerHTML = playing ? ICONS.pause : ICONS.play;
  b.setAttribute('aria-label', playing ? 'Pause' : 'Play');
  document.body.classList.toggle('paused', !playing);
  if ('mediaSession' in navigator) try { navigator.mediaSession.playbackState = state.howl ? (playing ? 'playing' : 'paused') : 'none'; } catch (e) {}
  document.title = playing && state.currentId ? `♪ ${displayTitle(byId(state.currentId))} — Weather Player` : 'Animal Crossing Weather Player';
  updatePositionState();
}

let seeking = false;
function renderProgress(force) {
  if (seeking && !force) return;
  const h = state.howl;
  const dur = h ? h.duration() : 0;
  const cur = h ? (+h.seek() || 0) : 0;
  const s = $('#seek');
  const pct = dur ? (cur / dur) : 0;
  s.value = Math.round(pct * 1000);
  s.style.setProperty('--pct', `${pct * 100}%`);
  $('#timeCur').textContent = fmtTime(cur);
  $('#timeDur').textContent = fmtTime(dur);
}

function renderModes() {
  document.querySelectorAll('[data-mode]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.mode === state.mode)));
  const pl = state.mode === 'playlist';
  const sh = $('#shuffleBtn'), rp = $('#repeatBtn');
  sh.disabled = !pl; rp.disabled = !pl;
  sh.title = pl ? 'Shuffle' : 'Hourly mode loops the song for this hour';
  rp.title = pl ? `Repeat: ${state.repeat}` : 'Hourly mode loops the song for this hour';
  sh.setAttribute('aria-pressed', String(state.shuffle));
  rp.setAttribute('aria-pressed', String(state.repeat !== 'off'));
  rp.innerHTML = state.repeat === 'one' ? ICONS.repeatOne : ICONS.repeat;
  rp.setAttribute('aria-label', `Repeat ${state.repeat}`);
  document.querySelectorAll('#weatherOverride button').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.w === state.weatherOverride)));
}

function renderList() {
  const list = $('#list');
  const n = state.tracks.length;
  $('#trackCount').textContent = n ? `(${n})` : '';
  $('#emptyState').hidden = n > 0;
  $('#clearBtn').hidden = !state.uploads.enabled || !state.tracks.some(t => t.source === 'upload');
  list.innerHTML = '';
  const ctx = currentContext();
  state.tracks.forEach((t) => {
    const li = el('li', { className: 'row' + (t.id === state.currentId ? ' active' : '') + (t.broken ? ' broken' : '') });
    li.draggable = true;
    li.dataset.id = t.id;

    const handle = el('span', { className: 'handle', title: 'Drag to reorder' }); handle.innerHTML = ICONS.grip;
    const thumb = el('img', { className: 'thumb', alt: '', loading: 'lazy',
      src: t.artUrl || placeholderArt(t.hour ?? 12, t.weather || 'sunny', 96) });
    const text = el('div', { className: 'row-text' });
    const title = el('div', { className: 'row-title' });
    if (t.id === state.currentId && state.playing) {
      const bars = el('span', { className: 'playing-bars' }); bars.innerHTML = '<i></i><i></i><i></i>'; title.append(bars);
    }
    title.append(displayTitle(t));
    const sub = el('div', { className: 'row-sub' });
    if (t.error) sub.append(el('span', { className: 'err', textContent: t.error }));
    else {
      if (t.source === 'folder') sub.append(el('span', { className: 'src-badge', textContent: 'Folder' }));
      sub.append([t.artist, t.format.toUpperCase()].filter(Boolean).join(' \u00B7 '));
    }
    text.append(title, sub);

    const tag = el('button', { type: 'button', className: 'tag-btn' + (t.hour == null && !t.weather ? ' any' : ''), textContent: tagLabel(t), title: 'Change when this song plays' });
    if (t.hour === ctx.hour) tag.style.outline = '2px solid var(--leaf)';
    tag.addEventListener('click', (e) => { e.stopPropagation(); state.editingId = state.editingId === t.id ? null : t.id; renderList(); });

    let rm;
    if (t.source === 'folder') {
      rm = el('span', { className: 'remove-btn', title: 'From the music folder' }); // remove it from the folder instead
    } else {
      rm = el('button', { type: 'button', className: 'icon-btn remove-btn' }); rm.innerHTML = ICONS.x;
      rm.setAttribute('aria-label', `Remove ${displayTitle(t)}`);
      rm.addEventListener('click', (e) => { e.stopPropagation(); removeTrack(t.id); });
    }

    li.append(handle, thumb, text, tag, rm);
    if (state.editingId === t.id) li.append(tagEditor(t));

    li.addEventListener('click', () => {
      if (t.broken) { toast(t.error && t.error.includes('browser') ? `${t.error}. Try another browser.` : 'This file can’t be played. It may be damaged.', 'error'); return; }
      if (t.id === state.currentId && state.howl) { togglePlay(); return; }
      try { if (Howler.ctx && Howler.ctx.state === 'suspended') Howler.ctx.resume(); } catch (e) {}
      loadTrack(t.id, { autoplay: true });
    });
    // Drag to reorder
    li.addEventListener('dragstart', (e) => { e.dataTransfer.setData('text/x-acwp-id', t.id); e.dataTransfer.effectAllowed = 'move'; li.classList.add('dragging'); });
    li.addEventListener('dragend', () => li.classList.remove('dragging'));
    li.addEventListener('dragover', (e) => { if (e.dataTransfer.types.includes('text/x-acwp-id')) { e.preventDefault(); li.classList.add('drag-over'); } });
    li.addEventListener('dragleave', () => li.classList.remove('drag-over'));
    li.addEventListener('drop', (e) => {
      const from = e.dataTransfer.getData('text/x-acwp-id');
      if (!from) return;
      e.preventDefault(); e.stopPropagation();
      li.classList.remove('drag-over');
      moveTrack(from, t.id);
    });
    list.append(li);
  });
}

function tagEditor(t) {
  const wrap = el('div', { className: 'tag-editor' });
  wrap.addEventListener('click', e => e.stopPropagation());
  const hourSel = el('select', { ariaLabel: 'Hour' });
  hourSel.append(el('option', { value: '', textContent: 'Any hour' }));
  for (let h = 0; h < 24; h++) hourSel.append(el('option', { value: String(h), textContent: fmtHour(h) }));
  hourSel.value = t.hour == null ? '' : String(t.hour);
  const wSel = el('select', { ariaLabel: 'Weather' });
  [['', 'Any weather'], ['sunny', 'Sunny'], ['rainy', 'Rainy'], ['snowy', 'Snowy']].forEach(([v, l]) => wSel.append(el('option', { value: v, textContent: l })));
  wSel.value = t.weather || '';
  const save = async (body) => {
    const before = { hour: t.hour, weather: t.weather, tagged: t.tagged };
    if (!body.reset) Object.assign(t, body, { tagged: true }); // show it straight away
    checkContext(true); renderList();
    try {
      Object.assign(t, await api(`tracks/${encodeURIComponent(t.id)}`, { method: 'PATCH', body }));
      tagSignature = tagSig(); // a later refresh shouldn't treat our own edit as news
    } catch (e) {
      Object.assign(t, before);
      toast(`Couldn’t save: ${e.message}`, 'error');
    }
    checkContext(true); // re-evaluate what should be playing
    renderList();
  };
  const onChange = () => save({ hour: hourSel.value === '' ? null : +hourSel.value, weather: wSel.value || null });
  hourSel.addEventListener('change', onChange);
  wSel.addEventListener('change', onChange);
  const done = el('button', { type: 'button', className: 'btn', textContent: 'Done' });
  done.addEventListener('click', () => { state.editingId = null; renderList(); });
  wrap.append(hourSel, wSel);
  if (t.tagged) {
    const reset = el('button', { type: 'button', className: 'btn btn-ghost', textContent: 'Use file name', title: 'Go back to the hour and weather from the file name' });
    reset.addEventListener('click', () => save({ reset: true }));
    wrap.append(reset);
  }
  wrap.append(done);
  return wrap;
}

function moveTrack(fromId, toId) {
  if (fromId === toId) return;
  const from = state.tracks.findIndex(t => t.id === fromId);
  const to = state.tracks.findIndex(t => t.id === toId);
  if (from < 0 || to < 0) return;
  const [t] = state.tracks.splice(from, 1);
  state.tracks.splice(to, 0, t);
  renderList(); saveOrderSoon();
}

function unloadCurrent() {
  if (state.howl) { state.howl.stop(); state.howl.unload(); }
  state.howl = null; state.currentId = null; state.playing = false;
  renderNowPlaying(); updateMediaSession();
}

async function removeTrack(id) {
  const t = byId(id);
  if (!t || t.source !== 'upload') return;
  try {
    await api(`tracks/${encodeURIComponent(id)}`, { method: 'DELETE' });
  } catch (e) {
    if (e.status !== 404) { toast(`Couldn’t remove “${displayTitle(t)}”: ${e.message}`, 'error'); return; }
  }
  const i = state.tracks.findIndex(x => x.id === id);
  if (i >= 0) state.tracks.splice(i, 1);
  if (state.currentId === id) unloadCurrent();
  tagSignature = tagSig();
  renderList();
}

async function clearAll() {
  const added = state.tracks.filter(t => t.source === 'upload');
  if (!added.length) return;
  const keep = state.tracks.length - added.length;
  if (!confirm(`Remove the ${added.length} song${added.length === 1 ? '' : 's'} added through the app? ` +
    'They are deleted from the server, for every device.' +
    (keep ? ' Songs from the music folder stay.' : ''))) return;
  try {
    await api('tracks?source=upload', { method: 'DELETE' });
  } catch (e) {
    toast(`Couldn’t remove the songs: ${e.message}`, 'error');
  }
  await loadLibrary();
  renderNowPlaying();
}

/* Toasts */
// A toast that stays until done() and whose text can change (upload progress).
function progressToast() {
  const t = el('div', { className: 'toast' });
  $('#toasts').append(t);
  return {
    set(msg) { t.textContent = msg; },
    done() { t.style.transition = 'opacity .3s'; t.style.opacity = '0'; setTimeout(() => t.remove(), 320); },
  };
}

function toast(msg, kind = '') {
  const t = el('div', { className: 'toast ' + kind, textContent: msg });
  $('#toasts').append(t);
  setTimeout(() => { t.style.transition = 'opacity .3s'; t.style.opacity = '0'; setTimeout(() => t.remove(), 320); }, kind === 'error' ? 6000 : 3200);
  while ($('#toasts').children.length > 3) $('#toasts').firstChild.remove();
}

/* =====================================================================
   13. VISUALIZER (frequency bars from AnalyserNode)
   ===================================================================== */
const viz = $('#viz');
const vctx = viz.getContext('2d');
const BAR_COUNT = 28;
const barLevels = new Float32Array(BAR_COUNT);
let lastSave = 0;

function sizeViz() {
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  viz.width = Math.round(viz.clientWidth * dpr);
  viz.height = Math.round(viz.clientHeight * dpr);
}

function drawViz(now) {
  const w = viz.width, h = viz.height;
  vctx.clearRect(0, 0, w, h);
  const live = state.playing && analyser && freqData;
  if (live) analyser.getByteFrequencyData(freqData);
  const usable = freqData ? Math.floor(freqData.length * 0.72) : 0; // skip the mostly-empty top end
  for (let i = 0; i < BAR_COUNT; i++) {
    let target = 0;
    if (live) {
      const a = Math.floor(Math.pow(i / BAR_COUNT, 1.4) * usable);
      const b = Math.max(a + 1, Math.floor(Math.pow((i + 1) / BAR_COUNT, 1.4) * usable));
      let sum = 0; for (let k = a; k < b; k++) sum += freqData[k];
      target = sum / (b - a) / 255;
    } else if (state.playing) {
      // Gentle animation when the analyser is unavailable (e.g. iOS)
      target = 0.25 + 0.2 * Math.sin(now / 380 + i * 0.7) * Math.sin(now / 910 + i * 0.3);
    }
    barLevels[i] += (target - barLevels[i]) * (target > barLevels[i] ? 0.5 : 0.12);
  }
  const gap = w / BAR_COUNT;
  const bw = gap * 0.56;
  for (let i = 0; i < BAR_COUNT; i++) {
    const v = Math.max(0.04, barLevels[i]);
    const bh = v * h * 0.92;
    const x = i * gap + (gap - bw) / 2;
    const y = h - bh;
    const hue = 120 - (i / BAR_COUNT) * 40; // leaf green -> teal
    vctx.fillStyle = `hsla(${hue + 20}, 55%, ${62 - v * 8}%, .88)`;
    vctx.beginPath();
    if (vctx.roundRect) vctx.roundRect(x, y, bw, bh, [bw / 2, bw / 2, 0, 0]); else vctx.rect(x, y, bw, bh);
    vctx.fill();
  }
}

function frame(now) {
  drawViz(now);
  if (state.howl && state.playing) {
    renderProgress(false);
    if (now - lastSave > 4000) { lastSave = now; saveSettings(); updatePositionState(); }
  }
  requestAnimationFrame(frame);
}

/* =====================================================================
   14. ADDING FILES (file picker + drag & drop): uploaded to the server,
       so every device on the network gets them.
   ===================================================================== */
async function addFiles(fileList) {
  const files = [...fileList];
  if (!files.length) return;
  if (!state.uploads.enabled) { toast('Adding songs is turned off on this server. Put them in the music folder instead.', 'error'); return; }
  if (state.uploading) { toast('Still uploading the last songs. Try again in a moment.', 'error'); return; }
  const rejected = [];
  const ok = files.filter((file) => {
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    const format = FORMATS[ext];
    if (!format) { rejected.push(`${file.name} (unsupported format)`); return false; }
    if (!Howler.codecs(format)) { rejected.push(`${file.name} (this browser can’t play .${ext})`); return false; }
    if (state.uploads.maxBytes && file.size > state.uploads.maxBytes) { rejected.push(`${file.name} (too large)`); return false; }
    return true;
  });

  let added = 0;
  if (ok.length) {
    state.uploading = true;
    renderUploadUI();
    const note = progressToast();
    for (let i = 0; i < ok.length; i++) {
      const file = ok[i];
      const label = ok.length > 1 ? `Uploading ${i + 1} of ${ok.length}` : `Uploading “${file.name}”`;
      note.set(`${label}…`);
      try {
        const res = await uploadFile(file, (p) => note.set(`${label}… ${Math.round(p * 100)}%`));
        res.rejected.forEach(r => rejected.push(`${r.name} (${r.reason})`));
        added += res.added.length;
        applyLibrary(res);
      } catch (e) {
        rejected.push(`${file.name} (${e.message})`);
        if (e.status === 0) break; // server gone: don't try the rest
      }
    }
    note.done();
    state.uploading = false;
    renderUploadUI();
  }

  if (rejected.length) toast(`Skipped ${rejected.length} file${rejected.length > 1 ? 's' : ''}: ${rejected.slice(0, 3).join(', ')}${rejected.length > 3 ? '…' : ''}`, 'error');
  if (added) {
    const tagged = state.tracks.filter(t => t.hour != null).length;
    toast(`Added ${added} song${added > 1 ? 's' : ''}${tagged ? ` · ${tagged} with an hour` : ''}`, 'ok');
    checkContext(true);
    if (!state.currentId) {
      const first = state.mode === 'auto' ? rankedCandidates(currentContext())[0] : state.tracks.find(t => !t.broken);
      if (first) loadTrack(first.id, { autoplay: false });
    }
  }
  renderList();
}

function setupDragAndDrop() {
  const overlay = $('#dropOverlay');
  let depth = 0;
  const hasFiles = (e) => e.dataTransfer && [...e.dataTransfer.types].includes('Files');
  window.addEventListener('dragenter', (e) => { if (!hasFiles(e)) return; depth++; overlay.classList.add('show'); });
  window.addEventListener('dragleave', (e) => { if (!hasFiles(e)) return; depth = Math.max(0, depth - 1); if (!depth) overlay.classList.remove('show'); });
  window.addEventListener('dragover', (e) => { if (hasFiles(e)) e.preventDefault(); });
  window.addEventListener('drop', (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault(); depth = 0; overlay.classList.remove('show');
    addFiles(e.dataTransfer.files);
  });
}

/* =====================================================================
   15. EVENT WIRING + STARTUP
   ===================================================================== */
function wireUI() {
  $('#prevBtn').innerHTML = ICONS.prev;
  $('#nextBtn').innerHTML = ICONS.next;
  $('#shuffleBtn').innerHTML = ICONS.shuffle;

  $('#playBtn').addEventListener('click', togglePlay);
  $('#nextBtn').addEventListener('click', next);
  $('#prevBtn').addEventListener('click', prev);

  const vol = $('#volume');
  vol.addEventListener('input', () => { state.volume = vol.value / 100; state.muted = false; applyVolume(); saveSoon(); });
  $('#muteBtn').addEventListener('click', () => { state.muted = !state.muted; if (!state.muted && state.volume === 0) state.volume = 0.5; applyVolume(); saveSoon(); });

  const seek = $('#seek');
  seek.addEventListener('input', () => {
    seeking = true;
    const d = state.howl ? state.howl.duration() : 0;
    $('#timeCur').textContent = fmtTime(d * seek.value / 1000);
    seek.style.setProperty('--pct', `${seek.value / 10}%`);
  });
  seek.addEventListener('change', () => {
    if (state.howl) { state.howl.seek(state.howl.duration() * seek.value / 1000); updatePositionState(); }
    seeking = false;
  });

  document.querySelectorAll('[data-mode]').forEach(b => b.addEventListener('click', () => setMode(b.dataset.mode)));
  $('#shuffleBtn').addEventListener('click', () => { state.shuffle = !state.shuffle; renderModes(); saveSoon(); });
  $('#repeatBtn').addEventListener('click', () => {
    state.repeat = { off: 'all', all: 'one', one: 'off' }[state.repeat];
    if (state.howl) state.howl.loop(shouldLoop());
    renderModes(); saveSoon();
  });
  document.querySelectorAll('#weatherOverride button').forEach(b => b.addEventListener('click', () => {
    state.weatherOverride = b.dataset.w; renderModes(); checkContext(); renderNowPlaying(); renderList(); saveSoon();
  }));

  const input = $('#fileInput');
  const pick = () => input.click();
  $('#addBtn').addEventListener('click', pick);
  $('#addBtn2').addEventListener('click', pick);
  $('#emptyState').addEventListener('click', (e) => { if (e.target === $('#emptyState')) pick(); });
  input.addEventListener('change', () => { addFiles(input.files); input.value = ''; });
  $('#clearBtn').addEventListener('click', clearAll);
  $('#rescanBtn').addEventListener('click', () => state.online ? rescanLibrary() : loadLibrary());

  const dlg = $('#locDialog');
  const openLoc = () => { $('#locStatus').textContent = ''; $('#cityResults').innerHTML = ''; dlg.showModal ? dlg.showModal() : dlg.setAttribute('open', ''); setTimeout(() => $('#cityInput').focus(), 50); };
  $('#locationBtn').addEventListener('click', openLoc);
  $('#weatherBtn').addEventListener('click', openLoc);
  $('#locClose').addEventListener('click', () => dlg.close());
  $('#geoBtn').addEventListener('click', useGeolocation);
  $('#citySearch').addEventListener('submit', (e) => { e.preventDefault(); searchCity($('#cityInput').value); });

  // Keyboard: space = play/pause, arrows = prev/next (when not typing)
  document.addEventListener('keydown', (e) => {
    if (e.target.closest('input, select, textarea, dialog')) return;
    if (e.code === 'Space') { e.preventDefault(); togglePlay(); }
    else if (e.key === 'ArrowRight' && e.shiftKey) next();
    else if (e.key === 'ArrowLeft' && e.shiftKey) prev();
  });

  window.addEventListener('resize', debounce(sizeViz, 150));
  window.addEventListener('pagehide', saveSettings);
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) { saveSettings(); return; }
    tickClock();
    if (Date.now() - lastWeather > WEATHER_REFRESH_MS) refreshWeather();
    if (Date.now() - lastLibrary > 60 * 1000) loadLibrary(); // pick up changes made on other devices
  });
}

let lastWeather = 0;
function refreshWeather() { lastWeather = Date.now(); fetchWeather(); }

async function loadSharedSettings() {
  try {
    const s = await api('settings');
    state.location = s.location || null;
    // Move a location saved by the old browser-only version to the server.
    if (!state.location) {
      const old = (() => { try { return JSON.parse(localStorage.getItem(SETTINGS_KEY) || '{}').location; } catch (e) { return null; } })();
      if (old && isFinite(old.lat) && isFinite(old.lon)) await setLocation(old);
    }
  } catch (e) {
    console.warn('Settings load failed', e);
  }
  renderLocation();
}

async function init() {
  if (!window.Howler || !window.Howl) {
    toast('The audio engine failed to load. Please reload the page.', 'error');
    return;
  }
  Howler.autoSuspend = false; // keep the AudioContext running so the visualizer path never goes silent
  loadSettings();
  wireUI();
  setupDragAndDrop();
  setupMediaSession();
  applyVolume();
  renderModes();
  renderLocation();
  renderWeather();
  sizeViz();
  tickClock();
  setInterval(tickClock, 1000);
  setInterval(refreshWeather, WEATHER_REFRESH_MS);
  requestAnimationFrame(frame);

  await Promise.all([loadSharedSettings(), loadLibrary()]);
  // Cue the last song (and position) if it still fits; otherwise the best song for now.
  if (state.tracks.length && !state.currentId) {
    let id = null, pos = 0;
    const last = byId(state.lastTrackId);
    if (state.mode === 'playlist' && last && !last.broken) { id = last.id; pos = state.lastPosition; }
    else if (state.mode === 'auto') {
      const ranked = rankedCandidates(currentContext());
      if (last && ranked[0] && (ranked[0].id === last.id)) { id = last.id; pos = state.lastPosition; }
      else if (ranked[0]) id = ranked[0].id;
    }
    if (id) loadTrack(id, { autoplay: false, startAt: pos });
  }
  renderList();
  renderNowPlaying();
  refreshWeather();
  if (!state.location) setTimeout(() => toast('Tip: tap the weather to set your town for live weather music.'), 1200);
}

init();
})();
