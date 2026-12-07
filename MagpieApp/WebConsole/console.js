const state = { running: false, providers: [], routeGroups: [], logs: [], inboxCount: 0 };
const byId = id => document.getElementById(id);
const post = payload => window.webkit?.messageHandlers?.magpie?.postMessage(payload);
const escapeHTML = value => String(value ?? '').replace(/[&<>'"]/g, character => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' }[character]));

function render() {
  const status = byId('statusPill');
  status.className = `pill ${state.running ? 'running' : 'stopped'}`;
  status.innerHTML = `<span class="dot"></span><span>${state.running ? 'Running' : 'Stopped'}</span>`;
  byId('toggleButton').textContent = state.running ? 'Stop runtime' : 'Start runtime';
  byId('providerCount').textContent = state.providers.length;
  byId('routeCount').textContent = state.routeGroups.length;
  byId('logCount').textContent = state.logs.length;
  byId('providers').innerHTML = state.providers.length ? state.providers.map(provider => `<div class="row"><div class="row-main"><div class="row-title">${escapeHTML(provider.name)}</div><div class="row-subtitle">${escapeHTML(provider.baseURL)} · ${escapeHTML(provider.model)}</div></div><span class="badge ${provider.enabled ? '' : 'off'}">${provider.enabled ? 'Enabled' : 'Disabled'}</span></div>`).join('') : '<p class="row-subtitle">No providers configured.</p>';
  byId('routes').innerHTML = state.routeGroups.length ? state.routeGroups.map(route => `<div class="row"><div class="row-main"><div class="row-title">${escapeHTML(route.name)}</div><div class="row-subtitle">${escapeHTML(route.match)}</div></div><span class="badge ${route.enabled ? '' : 'off'}">${route.enabled ? 'Enabled' : 'Disabled'}</span></div>`).join('') : '<p class="row-subtitle">No routes configured.</p>';
  byId('logs').innerHTML = state.logs.length ? state.logs.slice(0, 10).map(log => `<div class="row"><div class="row-main"><div class="row-title">${escapeHTML(log.method)} ${escapeHTML(log.path)}</div><div class="row-subtitle">${escapeHTML(log.providerID)} · ${escapeHTML(log.durationMilliseconds)} ms</div></div><span class="badge ${log.level === 'error' ? 'off' : ''}">${escapeHTML(log.level)}</span></div>`).join('') : '<p class="row-subtitle">No requests yet.</p>';
}

function showMessage(value) {
  byId('message').textContent = value;
  window.setTimeout(() => { byId('message').textContent = ''; }, 2800);
}

window.magpieReceive = encoded => {
  try { Object.assign(state, JSON.parse(decodeURIComponent(encoded))); render(); } catch { showMessage('Unable to read runtime snapshot.'); }
};
window.magpieReceiveAction = (action, encoded) => {
  if (action === 'export') {
    const data = atob(decodeURIComponent(encoded));
    const uri = `magpie://import?payload=${encodeURIComponent(btoa(data))}`;
    navigator.clipboard?.writeText(uri);
    showMessage('Import deep link copied to clipboard.');
  }
};

byId('toggleButton').addEventListener('click', () => post({ action: 'toggle' }));
byId('exportButton').addEventListener('click', () => post({ action: 'export' }));
byId('importInput').addEventListener('change', event => {
  const file = event.target.files?.[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => post({ action: 'import', payload: btoa(String(reader.result)) });
  reader.readAsText(file);
  showMessage('Import sent to Magpie.');
});
post({ action: 'snapshot' });
render();
