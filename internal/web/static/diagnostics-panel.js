// Settings → Modules → Diagnostics: a read-only health summary so a slow or
// failing server can be understood without reading logs.
const escapeHTML = (value) =>
  String(value).replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[ch]);

export function formatUptime(seconds) {
  const total = Math.max(0, Math.floor(seconds));
  const days = Math.floor(total / 86400), hours = Math.floor((total % 86400) / 3600), minutes = Math.floor((total % 3600) / 60);
  if (days) return `${days}d ${hours}h`;
  if (hours) return `${hours}h ${minutes}m`;
  return `${minutes}m`;
}

function rows(list, empty) {
  if (!list.length) return `<p class="diagnostics-empty">${empty}</p>`;
  return `<ul class="diagnostics-list">${list
    .map((item) => `<li><span>${escapeHTML(item.method)} ${escapeHTML(item.path)}</span><small>${item.status} · ${item.duration_ms} ms · ${escapeHTML(new Date(item.at).toLocaleTimeString())}</small></li>`)
    .join("")}</ul>`;
}

export function diagnosticsHTML(data) {
  const stat = (label, value) => `<div><strong>${escapeHTML(value)}</strong><span>${label}</span></div>`;
  return `
    <div class="diagnostics-stats">
      ${stat("Uptime", formatUptime(data.uptime_seconds))}
      ${stat("Memory in use", `${Number(data.heap_mb).toFixed(0)} MB`)}
      ${stat("Requests", Number(data.requests).toLocaleString())}
      ${stat("Server errors", Number(data.failures).toLocaleString())}
      ${stat("Libraries", data.libraries)}
      ${stat("Goroutines", data.goroutines)}
    </div>
    <h3>Slowest requests</h3>${rows(data.slow || [], "Nothing has been slow since the server started.")}
    <h3>Recent server errors</h3>${rows(data.errors || [], "No server errors since the server started.")}`;
}

export function mountDiagnostics(document, fetchJSON = (url) => fetch(url, { cache: "no-store" }).then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))) {
  const panel = document.querySelector('[data-settings-panel="modules"]');
  if (!panel || panel.querySelector("#diagnostics")) return;
  panel.insertAdjacentHTML("beforeend", `<details class="settings-accordion" id="diagnostics"><summary><span><strong>Diagnostics</strong><small>Server health at a glance</small></span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m8 10 4 4 4-4" /></svg></summary><div class="settings-accordion-body" id="diagnostics-body" aria-live="polite"></div></details>`);
  const details = panel.querySelector("#diagnostics");
  const body = panel.querySelector("#diagnostics-body");
  details.addEventListener("toggle", async () => {
    if (!details.open) return;
    body.textContent = "Loading…";
    try {
      body.innerHTML = diagnosticsHTML(await fetchJSON("/api/diagnostics"));
    } catch {
      body.textContent = "Diagnostics are unavailable right now.";
    }
  });
}
