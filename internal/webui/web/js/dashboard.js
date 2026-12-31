// Übersicht (Dashboard): Status-Kacheln, Live-Netzwerke, Soll-Kurzinfo und Drift rendern.
import { esc, el, fmtTime, qs } from "./util.js";
import { renderDrift } from "./drift.js";
import { get } from "./state.js";

// Einzelne Kachel: div.card > .card-label + .card-value + .card-sub
function card(label, value, sub) {
  const node = el("div", "card");
  node.append(
    el("div", "card-label", label),
    el("div", "card-value", String(value)),
    el("div", "card-sub", sub ?? ""),
  );
  return node;
}

// Schlüssel/Wert-Zeile der Soll-Kurzinfo (span + strong).
function kvRow(label, value) {
  const row = el("div", "kv");
  row.append(el("span", null, label), el("strong", null, value || "—"));
  return row;
}

export function renderDashboard(status) {
  // Akzeptiert reinen Status oder (von app.js) den ganzen State.
  const s =
    status?.status && typeof status.status === "object" ? status.status : status || {};
  const network = Array.isArray(s.network) ? s.network : [];
  const drift = Array.isArray(s.drift) ? s.drift : null;

  const cards = qs("#cards");
  if (cards) {
    cards.textContent = "";
    cards.append(
      card("Erreichbarkeit", s.reachable ? "Online" : "Offline", fmtTime(s.checkedAt)),
      card("Modus", s.mock ? "Mock" : "Echt", s.apUrl || ""),
      card(
        "SSIDs aktiv",
        network.length,
        network.map((n) => n?.essid).filter(Boolean).join(", "),
      ),
      card(
        "Drift",
        drift?.length ?? 0,
        drift == null ? "unbekannt" : drift.length ? "Abweichungen gefunden" : "keine Abweichung",
      ),
    );
  }

  const tableBox = qs("#network-table");
  if (tableBox) {
    const rows = network.length
      ? network
          .map(
            (n) =>
              `<tr><td>${esc(n?.essid)}</td><td>${esc(n?.radioBand)}</td><td>${esc(n?.clients ?? 0)}</td></tr>`,
          )
          .join("")
      : `<tr><td colspan="3">Keine Netzwerke vom AP gemeldet (offline oder keine SSID)</td></tr>`;
    tableBox.innerHTML =
      `<div class="table-wrap"><table class="tbl"><thead><tr><th>ESSID</th><th>Radio</th><th>Clients</th></tr></thead><tbody>` +
      rows +
      `</tbody></table></div>`;
  }

  const desiredBox = qs("#desired-summary");
  if (desiredBox) {
    const desired = s.desired || get().desired;
    const radius = desired?.radiusServer || {};
    const radiusText = [radius.name, radius.host ? `${radius.host}:${radius.port ?? ""}` : ""]
      .filter(Boolean)
      .join(" · ");
    const essids = (desired?.ssids || []).map((ssid) => ssid?.essid).filter(Boolean).join(", ");
    desiredBox.textContent = "";
    desiredBox.append(
      kvRow("Radius", radiusText),
      kvRow("SSIDs", essids),
      kvRow("BandSteering", desired?.radio?.bandSteering || ""),
    );
  }

  const raw = qs("#show-network-raw");
  if (raw) raw.textContent = s.showNetwork || "(keine Ausgabe)";

  renderDrift(qs("#drift-list"), s.drift);
}

// Kein eigenes Abo nötig: app.js ruft renderDashboard bei Statusänderung auf.
export function mountDashboard() {
  const status = get().status;
  if (status) renderDashboard(status);
  return { update: renderDashboard };
}
