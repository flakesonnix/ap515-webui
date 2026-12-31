const KEY = "ap515-token";

export function getToken() {
  try {
    return sessionStorage.getItem(KEY) ?? "";
  } catch {
    return "";
  }
}

export function setToken(t) {
  const value = String(t ?? "").trim();
  try {
    if (!value) {
      sessionStorage.removeItem(KEY);
    } else {
      sessionStorage.setItem(KEY, value);
    }
  } catch {
    // Storage unavailable (e.g. privacy mode); ignore.
  }
}

export function clearToken() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // Storage unavailable (e.g. privacy mode); ignore.
  }
}

export function hasToken() {
  return getToken().length > 0;
}

export function promptToken() {
  const t = window.prompt(
    "API-Token (leer lassen, wenn der Server ohne Token läuft):",
    getToken(),
  );
  if (t === null) return null;
  setToken(t);
  return getToken();
}
