// Clients: `show clients list` laden, als Tabelle und Signal-Diagramm zeigen.
import { esc, qs, el } from "./util.js";
import { show } from "./api.js";
import { drawHBarChart } from "./charts.js";

// Zeilen ohne MAC werden übersprungen; IP, Signal und ESSID sind Best-Effort.
export function parseClientsText(text) {
  const ausgeschlossen = new Set(["g", "a", "client", "clients"]);
  const rows = [];
  for (const line of String(text ?? "").split(/\r?\n/)) {
    const macMatch = line.match(/([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}/);
    if (!macMatch) continue;
    const mac = macMatch[0];
    const ipMatch = line.match(/\b\d{1,3}(\.\d{1,3}){3}\b/);
    const ip = ipMatch ? ipMatch[0] : "";

    // MAC/IP aus dem Rest entfernen, damit sie nicht als ESSID zählen.
    let rest = line.replace(mac, " ");
    if (ipMatch) rest = rest.replace(ipMatch[0], " ");

    // Signal: zuerst `<Wert>dBm`, sonst nackte Ganzzahl in -100..0.
    let signal = null;
    const dbmMatch = rest.match(/(-?\d+)\s*dBm/);
    if (dbmMatch) {
      signal = Number.parseInt(dbmMatch[1], 10);
      rest = rest.replace(dbmMatch[0], " ");
    } else {
      const tokens = rest.split(/\s+/).filter(Boolean);
      const index = tokens.findIndex((token) => {
        if (!/^-?\d+$/.test(token)) return false;
        const wert = Number.parseInt(token, 10);
        return wert >= -100 && wert <= 0;
      });
      if (index >= 0) {
        signal = Number.parseInt(tokens[index], 10);
        tokens.splice(index, 1);
        rest = tokens.join(" ");
      }
    }

    // ESSID: längster Rest-Token mit Buchstabe, ohne Ausschlussliste.
    let essid = "";
    for (const token of rest.split(/\s+/).filter(Boolean)) {
      if (!/\p{L}/u.test(token)) continue;
      if (ausgeschlossen.has(token.toLowerCase())) continue;
      if (token.length > essid.length) essid = token;
    }

    rows.push({ mac, ip, essid, signal });
  }
  return rows;
}

// Clients laden; Rohtext, Tabelle und Signal-Balken aktualisieren.
export async function refreshClients() {
  const box = qs("#clients-table");
  if (!box) return;
  // Canvas vor dem Überschreiben sichern, damit es wiederverwendet wird.
  const preservedCanvas = qs("#clients-chart", box);
  box.textContent = "Lade…";
  try {
    const { output } = await show("show clients list");
    const raw = qs("#clients-raw");
    if (raw) raw.textContent = output ?? "";
    const rows = parseClientsText(output ?? "");
    if (!rows.length) {
      box.innerHTML = '<p class="empty-note">Keine Clients erkannt (Rohtext unten).</p>';
    } else {
      box.innerHTML =
        `<table class="tbl"><thead><tr><th>MAC</th><th>IP</th><th>ESSID</th><th>Signal dBm</th></tr></thead><tbody>` +
        rows
          .map(
            (r) =>
              `<tr><td>${esc(r.mac)}</td><td>${esc(r.ip)}</td><td>${esc(r.essid)}</td><td>${esc(r.signal ?? "")}</td></tr>`,
          )
          .join("") +
        `</tbody></table>`;
    }

    // Canvas an den Anfang setzen (vor der Tabelle) und Balken zeichnen.
    let canvas = qs("#clients-chart", box) || preservedCanvas;
    if (!canvas) {
      canvas = el("canvas");
      canvas.id = "clients-chart";
    }
    box.insertBefore(canvas, qs("table.tbl", box) || box.firstChild);
    drawHBarChart(
      canvas,
      rows
        .filter((r) => r.signal != null)
        .map((r) => ({ label: r.mac, value: Math.abs(r.signal), color: "#7cc4ff" })),
      { unit: " dBm" },
    );
  } catch (e) {
    box.innerHTML = `<p class="msg-err">${esc(e?.message ?? e)}</p>`;
  }
}

// Button einmalig binden.
export function mountClients() {
  const btn = qs("#btn-refresh-clients");
  if (btn && !btn.dataset.bound) {
    btn.dataset.bound = "1";
    btn.addEventListener("click", () => refreshClients());
  }
  return { refresh: refreshClients };
}
