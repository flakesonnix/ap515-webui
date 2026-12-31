// Drift-Anzeige: Soll-Konfiguration gegen AP-Status vergleichen.

import { esc } from "./util.js";
import { qs } from "./util.js";

/** Drift-Liste in `container` rendern; Box-Klasse an Zustand anpassen. */
export function renderDrift(container, drift) {
  if (!container) return;
  const box = container.closest(".drift-box");
  if (!drift || drift.length === 0) {
    container.innerHTML = `<p class="drift-ok">✓ Kein Drift — AP entspricht der Soll-Konfiguration.</p>`;
    box?.classList.add("drift-ok");
    box?.classList.remove("drift-bad");
    return;
  }
  box?.classList.add("drift-bad");
  box?.classList.remove("drift-ok");
  const items = drift.map((d) => `<li>${esc(d)}</li>`).join("");
  container.innerHTML = `<p class="drift-bad">${drift.length} Abweichung(en) zwischen Soll und AP:</p><ul>${items}</ul>`;
}

/** Komfort-Wrapper: `update(status)` aktualisiert `#drift-list`. */
export function mountDrift() {
  return {
    update(status) {
      renderDrift(qs("#drift-list"), status?.drift);
    },
  };
}
