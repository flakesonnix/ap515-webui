// SSE client for live updates.
//
// Limitation: EventSource cannot send the X-AP515-Token header, so a
// token-protected server may reject this stream. That is tolerated: the
// app polls regularly as a fallback, and errors here are given up on
// silently after a few retries.

const MAX_ATTEMPTS = 3;
const RECONNECT_MS = 10_000; // manual reconnect delay when CLOSED

export function connectSSE(onEvent, { onStatus } = {}) {
  let source = null;
  let attempts = 0;
  let disposed = false;
  let stopped = false;
  let reconnectTimer = null;

  function clearReconnect() {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function closeSource() {
    if (source) {
      try {
        source.close();
      } catch {
        // Ignore close errors.
      }
      source = null;
    }
  }

  // After MAX_ATTEMPTS consecutive failures: stop; app polling takes over.
  function giveUp() {
    stopped = true;
    clearReconnect();
    closeSource();
    console.debug("[sse] giving up after repeated errors; polling fallback");
  }

  function scheduleReconnect() {
    clearReconnect();
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      if (!disposed && !stopped) connect();
    }, RECONNECT_MS);
  }

  function reportError() {
    try {
      onStatus?.("error");
    } catch {
      // Ignore listener errors.
    }
  }

  function connect() {
    if (disposed || stopped) return;
    clearReconnect();
    let es;
    try {
      es = new EventSource("/api/events");
    } catch {
      // No EventSource support (or constructor failed): polling fallback.
      attempts++;
      reportError();
      if (attempts >= MAX_ATTEMPTS) giveUp();
      else scheduleReconnect();
      return;
    }
    source = es;

    es.onopen = () => {
      attempts = 0;
    };

    es.onmessage = (e) => {
      if (disposed || stopped) return;
      let ev;
      try {
        ev = JSON.parse(e.data);
      } catch {
        return; // Ignore malformed frames.
      }
      attempts = 0;
      try {
        onEvent?.(ev);
      } catch {
        // Ignore listener errors.
      }
    };

    es.onerror = () => {
      if (disposed || stopped) return;
      attempts++;
      reportError();
      if (attempts >= MAX_ATTEMPTS) {
        giveUp();
        return;
      }
      // CONNECTING: the browser auto-reconnects on its own. Only a
      // CLOSED source needs a manual reconnect.
      const closedState =
        typeof EventSource !== "undefined" && typeof EventSource.CLOSED === "number"
          ? EventSource.CLOSED
          : 2;
      if (source === es && es.readyState === closedState) {
        scheduleReconnect();
      }
    };
  }

  connect();

  return function dispose() {
    if (disposed) return;
    disposed = true;
    clearReconnect();
    closeSource();
  };
}
