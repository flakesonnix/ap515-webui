// Hash-Router: zeigt passende <section data-view> an und markiert Nav-Link.
import { qs, qsa } from "./util.js";

export const VALID_ROUTES = Object.freeze([
  "dashboard",
  "clients",
  "config",
  "apply",
  "history",
  "raw",
]);

// Aus "#/<name>" lesen, ungültig/leer → "dashboard".
export function currentRoute() {
  const name = location.hash.replace(/^#\/?/, "").split("/")[0];
  return VALID_ROUTES.includes(name) ? name : "dashboard";
}

export function initRouter(onRoute) {
  function apply() {
    const r = currentRoute();
    qsa("[data-view]").forEach((s) => {
      s.hidden = s.dataset.view !== r;
    });
    qsa("a[data-route]").forEach((a) => {
      const aktiv = a.dataset.route === r;
      a.classList.toggle("active", aktiv);
      if (aktiv) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    });
    document.title = `ap515-webui · ${r}`;
    onRoute?.(r);
  }

  window.addEventListener("hashchange", apply);
  apply();
  return {
    navigate(r) {
      location.hash = "#/" + r;
    },
    refresh: apply,
  };
}
