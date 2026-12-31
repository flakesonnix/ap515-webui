// Bootstrap: verdrahtet Router, Status, SSE und alle Views.
import { qs } from "./util.js";
import { getStatus, getConfig } from "./api.js";
import { state, get, set, subscribe } from "./state.js";
import { initRouter, currentRoute } from "./router.js";
import { connectSSE } from "./sse.js";
import { promptToken, clearToken, hasToken, getToken } from "./token.js";
import { renderDashboard } from "./dashboard.js";
import { mountClients, refreshClients } from "./clients.js";
import { mountEditor } from "./editor.js";
import { mountHistory, refreshHistory } from "./history.js";
import { mountRaw } from "./raw.js";
import { mountApply, renderApplySummary } from "./apply.js";

// Zuletzt gerendertes Status-Objekt (Referenzvergleich fürs Dashboard).
let lastStatusRef = state.status;

// Kopfzeilen-Pill + Mock-Badge aus Status bzw. Fehler setzen.
function updatePill(st, err) {
  const pill = qs("#status-pill");
  const badge = qs("#mock-badge");
  if (badge) badge.hidden = !st?.mock;
  if (!pill) return;
  if (err || !st) {
    pill.textContent = "Offline";
    pill.className = "status-pill bad";
    return;
  }
  pill.textContent = st.reachable
    ? st.mock
      ? "Mock · AP simuliert"
      : "Online"
    : "AP nicht erreichbar";
  pill.className =
    "status-pill " + (st.reachable && !st.mock ? "ok" : st.mock ? "mock" : "bad");
}

// Status vom Server laden und in den Store schreiben.
async function refreshStatus() {
  try {
    const st = await getStatus();
    set({ status: st, mock: !!st.mock, reachable: !!st.reachable, lastError: "" });
    updatePill(st);
  } catch (e) {
    set({ lastError: e.message, reachable: false });
    updatePill(null, e);
  }
}

// Soll-Konfiguration laden; Editor ggf. mitinitialisieren.
async function loadConfig() {
  try {
    const c = await getConfig();
    set({ desired: c.desired, stored: c.stored });
    if (currentRoute() === "config") mountEditor();
    renderApplySummary();
  } catch (e) {
    set({ lastError: e.message });
  }
}

// Token-Button-Beschriftung aus vorhandenem Token ableiten.
function updateTokenBtn() {
  const btn = qs("#token-btn");
  if (btn) btn.textContent = hasToken() ? "Token ✓" : "Token";
}

// Dashboard nur bei neuem Status rendern, Apply-Summary bei jeder Änderung.
subscribe(() => {
  const s = get();
  if (s.status && s.status !== lastStatusRef) {
    lastStatusRef = s.status;
    renderDashboard(s.status);
  }
  renderApplySummary();
});

// Routenwechsel: View mounten (idempotent) und Daten frisch laden.
initRouter((route) => {
  if (route === "clients") {
    mountClients();
    refreshClients();
  }
  if (route === "config") {
    if (!get().desired) loadConfig().then(() => mountEditor());
    else mountEditor();
  }
  if (route === "history") {
    mountHistory();
    refreshHistory();
  }
  if (route === "raw") mountRaw();
  if (route === "dashboard" && get().status) renderDashboard(get().status);
});

// Apply-Callback verdrahten; History/Clients nur binden, Refresh per Route.
mountApply(() => {
  refreshStatus();
  refreshHistory();
});
mountHistory();
mountClients();

// Token-Eingabe: promptToken() speichert selbst; danach Verbindung prüfen.
qs("#token-btn")?.addEventListener("click", () => {
  const t = promptToken();
  if (t === null) return;
  updateTokenBtn();
  refreshStatus();
  loadConfig();
});

// Live-Ereignisse: Status/Konfiguration nachziehen.
connectSSE((ev) => {
  if (ev?.type === "applied" || ev?.type === "config") {
    refreshStatus();
    refreshHistory();
    loadConfig();
  } else if (ev?.type === "status") {
    refreshStatus();
  }
});

// Polling als Fallback, falls SSE ausfällt.
setInterval(refreshStatus, 15000);

// Start: Token-Label setzen und Status/Konfiguration parallel laden.
(async () => {
  updateTokenBtn();
  await Promise.allSettled([loadConfig(), refreshStatus()]);
  if (currentRoute() === "config") mountEditor();
})();
