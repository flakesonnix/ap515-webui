// Anwenden: Soll-Übersicht und Bestätigungsdialog
import { esc, qs } from "./util.js";
import { get, set } from "./state.js";
import { apply as applyCfg } from "./api.js";

// Soll-Konfiguration als Kennwerte anzeigen
export function renderApplySummary() {
  const box = qs("#apply-summary");
  const cfg = get().desired;
  if (!box) return;
  if (!cfg) {
    box.innerHTML = '<p class="hint">Keine Soll-Konfiguration geladen.</p>';
    return;
  }
  box.innerHTML =
    `<div class="kv"><span>Radius</span><strong>${esc(cfg.radiusServer?.name || "")} · ${esc(cfg.radiusServer?.host || "")}:${esc(cfg.radiusServer?.port ?? "")}</strong></div>` +
    (cfg.ssids || [])
      .map(
        (s) =>
          `<div class="kv"><span>${esc(s.profile)}</span><strong>${esc(s.essid)} (${esc(s.type)}, ${s.enable ? "aktiv" : "deaktiviert"})</strong></div>`,
      )
      .join("") +
    `<div class="kv"><span>ARM</span><strong>${esc(cfg.radio?.bandSteering || "")} · ${esc((cfg.radio?.wideBands || []).join(","))}</strong></div>`;
}

// Ergebniszeile setzen: ok=true → msg-ok, ok=false → msg-err, sonst msg
export function showApplyResult(text, ok) {
  const box = qs("#apply-result");
  if (!box) return;
  box.textContent = text;
  box.className = ok === true ? "msg-ok" : ok === false ? "msg-err" : "msg";
}

// Dialog-Buttons einmalig binden
export function mountApply(onApplied) {
  renderApplySummary();

  const openBtn = qs("#btn-apply-open");
  if (!openBtn || openBtn.dataset.bound) return;
  openBtn.dataset.bound = "1";

  const modal = qs("#apply-modal");
  const modalText = qs("#apply-modal-text");
  const cancelBtn = qs("#btn-apply-cancel");
  const confirmBtn = qs("#btn-apply-confirm");

  // Dialog schließen
  const close = () => {
    if (modal) modal.hidden = true;
  };

  // Dialog mit ESSID-Liste öffnen
  openBtn.addEventListener("click", () => {
    const cfg = get().desired;
    const essids = (cfg?.ssids || []).map((s) => s.essid).join(", ");
    if (modalText) {
      modalText.textContent = `Folgende Konfiguration wird per Instant-API auf den AP gepusht (Secrets serverseitig ersetzt):\n${essids}`;
    }
    if (modal) modal.hidden = false;
  });

  // Schließen: Abbrechen, Overlay-Klick und Escape
  cancelBtn?.addEventListener("click", close);
  modal?.addEventListener("click", (e) => {
    if (e.target === modal) close();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") close();
  });

  // Bestätigen: Konfiguration pushen
  confirmBtn?.addEventListener("click", async () => {
    close();
    showApplyResult("Anwenden läuft… (kann bis zu ~1 Minute dauern)");
    try {
      const cfg = get().desired;
      const res = await applyCfg(cfg);
      showApplyResult(`✓ ${res.message}`, true);
      set({ desired: cfg, stored: true });
      onApplied?.(res);
    } catch (e) {
      showApplyResult(`✗ ${e.message}`, false);
      onApplied?.(null, e);
    }
  });
}
