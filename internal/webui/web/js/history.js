// Verlauf: Einträge laden und als Tabelle anzeigen
import { esc, fmtTime, qs } from "./util.js";
import { getHistory } from "./api.js";
import { set } from "./state.js";

// Eintrag: {time:iso, action:string, ok:bool, message:string, essids?:string[]}
export async function refreshHistory() {
  const box = qs("#history-table");
  if (!box) return;
  box.textContent = "Lade…";
  try {
    const data = await getHistory(100);
    const entries = data.entries || [];
    set({ history: entries });
    if (!entries.length) {
      box.innerHTML = '<p class="hint">Noch keine Einträge.</p>';
      return;
    }
    box.innerHTML =
      `<div class="table-wrap"><table class="tbl"><thead><tr><th>Zeit</th><th>Aktion</th><th>OK</th><th>ESSIDs</th><th>Meldung</th></tr></thead><tbody>` +
      entries
        .slice()
        .reverse()
        .map(
          (e) =>
            `<tr><td>${esc(fmtTime(e.time))}</td><td>${esc(e.action)}</td><td>${e.ok ? '<span class="ok">✓</span>' : '<span class="bad">✗</span>'}</td><td>${esc((e.essids || []).join(", "))}</td><td>${esc(e.message || "")}</td></tr>`,
        )
        .join("") +
      `</tbody></table></div>`;
  } catch (e) {
    box.innerHTML = `<p class="msg-err">${esc(e.message)}</p>`;
  }
}

// Refresh-Button einmalig binden
export function mountHistory() {
  const btn = qs("#btn-refresh-history");
  if (btn && !btn.dataset.bound) {
    btn.dataset.bound = "1";
    btn.addEventListener("click", () => refreshHistory());
  }
  return { refresh: refreshHistory };
}
