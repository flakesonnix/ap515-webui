import { getToken, promptToken } from "./token.js";

// Token header name must match server auth (X-AP515-Token).
// No secrets in frontend code/URLs (token header only).

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

async function request(path, { method = "GET", body = null, retry401 = true } = {}) {
  const headers = {};
  if (body != null) headers["Content-Type"] = "application/json";
  const tok = getToken();
  if (tok) headers["X-AP515-Token"] = tok;

  const resp = await fetch(path, {
    method,
    headers,
    body: body != null ? JSON.stringify(body) : undefined,
  });
  const data = await resp.json().catch(() => null);

  if (resp.status === 401 && retry401) {
    const t = promptToken();
    if (t) {
      return request(path, { method, body, retry401: false });
    }
  }
  if (!resp.ok) throw new ApiError(data?.error || `HTTP ${resp.status} bei ${path}`, resp.status);
  return data;
}

export function healthz() {
  return request("/healthz");
}

export function getStatus() {
  return request("/api/status");
}

export function getConfig() {
  return request("/api/config");
}

export function putConfig(cfg) {
  return request("/api/config", { method: "PUT", body: cfg });
}

export function render(cfg) {
  return request("/api/render", { method: "POST", body: cfg });
}

export function apply(cfg) {
  return request("/api/apply", { method: "POST", body: cfg });
}

export function getHistory(limit = 100) {
  return request(`/api/history?limit=${encodeURIComponent(limit)}`);
}

export function show(cmd) {
  return request("/api/show", { method: "POST", body: { cmd } });
}
