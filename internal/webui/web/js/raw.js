// Rohbefehl ausführen. Allowlist: Server akzeptiert nur `show network|running-config|version|clients list`.
import { qs } from "./util.js";
import { show } from "./api.js";

export async function runRaw() {
  const sel = qs("#raw-cmd"), out = qs("#raw-out");
  if (!sel || !out) return;
  const cmd = sel.value;
  out.textContent = `$ ${cmd}\n… läuft …`;
  try {
    const data = await show(cmd);
    out.textContent = `$ ${cmd}\n\n${data.output || ""}`;
  } catch (e) {
    out.textContent = `$ ${cmd}\n\n⚠ ${e.message}`;
  }
}

export function mountRaw() {
  const btn = qs("#btn-raw-run");
  if (btn && !btn.dataset.bound) {
    btn.dataset.bound = "1";
    btn.addEventListener("click", () => runRaw());
  }
  const sel = qs("#raw-cmd");
  sel?.addEventListener("change", () => runRaw());
  return { run: runRaw };
}
