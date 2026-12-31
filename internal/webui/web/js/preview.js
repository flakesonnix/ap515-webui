import { debounce, qs } from "./util.js";
import { render } from "./api.js";

// Vorschau: immer Platzhalter-CLI vom Server (Secrets nie im Browser).
export function mountPreview(getCfg) {
  const pre = qs("#preview");
  if (!pre) return { refresh() {}, queue() {} };

  // Sequenznummer verwirft veraltete Antworten langsamer Requests.
  let seq = 0;

  async function refresh() {
    const my = ++seq;
    try {
      const cfg = getCfg();
      if (!cfg) return;
      const { cli } = await render(cfg);
      if (my !== seq) return;
      pre.textContent = cli;
      pre.classList.remove("preview-err");
    } catch (e) {
      if (my !== seq) return;
      pre.textContent =
        "⚠ " + e.message + "\n\n(client-render nicht verfügbar — Eingaben prüfen)";
      pre.classList.add("preview-err");
    }
  }

  const debounced = debounce(refresh, 300);
  return { refresh, queue: debounced };
}
