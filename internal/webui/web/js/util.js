// Kleine DOM-/String-Hilfsfunktionen ohne Abhängigkeiten.

/** HTML-Escaping für sichereres Einbetten von Werten in Markup. */
export function esc(v) {
  return String(v ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

/** Erstes Element, das auf `sel` passt (oder `null`). */
export function qs(sel, root = document) {
  return root.querySelector(sel);
}

/** Alle Elemente, die auf `sel` passen, als Array. */
export function qsa(sel, root = document) {
  return Array.from(root.querySelectorAll(sel));
}

/** Element erstellen; `cls` und `text` sind optional. */
export function el(tag, cls, text) {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text != null) node.textContent = text;
  return node;
}

/** ISO-Zeit als de-DE-Locale-String; ungültige Eingaben unverändert zurückgeben. */
export function fmtTime(iso) {
  if (iso == null || iso === "") return iso ?? "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString("de-DE");
}

/** Verzögert `fn` um `ms` Millisekunden; mit `.cancel()` abbrechbar. */
export function debounce(fn, ms = 250) {
  let timer = null;
  function wrapper(...args) {
    clearTimeout(timer);
    timer = setTimeout(() => {
      timer = null;
      fn(...args);
    }, ms);
  }
  wrapper.cancel = () => {
    clearTimeout(timer);
    timer = null;
  };
  return wrapper;
}

/** Booleschen Wert als deutsches „ja“/„nein“ darstellen. */
export function boolText(b) {
  return b ? "ja" : "nein";
}

/** Text an Zeilenumbrüchen (LF oder CRLF) in Zeilen aufteilen. */
export function lines(text) {
  return String(text ?? "").split(/\r?\n/);
}

/** Text als Datei über einen temporären Download-Link herunterladen. */
export function downloadText(filename, text) {
  const blob = new Blob([text ?? ""], { type: "text/plain;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
