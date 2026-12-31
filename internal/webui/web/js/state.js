// Kleiner Pub/Sub-Store
const listeners = new Set();

export const state = {
  status: null,
  desired: null,
  stored: false,
  history: [],
  lastError: "",
  mock: false,
  reachable: false,
};

export function get() {
  return state;
}

function notify() {
  for (const fn of listeners) {
    try {
      fn(state);
    } catch {
      // Fehler eines Listeners ignorieren, übrige weiter benachrichtigen
    }
  }
}

export function set(patch) {
  Object.assign(state, patch);
  notify();
}

export function subscribe(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function resetTransient() {
  set({ lastError: "" });
}
