# Troubleshooting

Each section follows the same pattern: **symptom → cause → fix**.
Environment variable names below refer to the server's environment file
(see `examples/ap515-webui.env.example`, installed as `/etc/ap515-webui.env`,
mode `0600 root:root`).

Quick triage, in order:

```sh
# Direct CLI diagnosis against the AP (JSON output, no server needed):
./ap515-webui -once

# Reachability of the AP admin API from the host running the server:
curl -k https://10.8.0.141:4343

# Service log (when deployed via systemd):
journalctl -u ap515-webui
```

---

## UI loads, but status shows Offline / "AP nicht erreichbar"

**Cause:** The web UI itself is served fine, but the server cannot reach or
talk to the AP over its admin API.

**Fix:**

1. Check `AP515_AP_URL`. In the homelab deployment it must be
   `https://10.8.0.141:4343` (example value in
   `examples/ap515-webui.env.example`). A wrong host, port, or scheme
   (`http://` instead of `https://`) looks exactly like an unreachable AP.
2. Check that outbound access to the AP is allowed from the server host:
   - Firewall rules on the host / between host and AP.
   - If the systemd unit restricts egress, check `IPAddressAllow`
     (the AP IP must be allowed, not only `localhost`).
3. Check the AP itself: powered on, LAN link up, reachable on the LAN.
4. Verify from the host running the server (bypassing any proxy):

   ```sh
   curl -k https://10.8.0.141:4343
   ```

   `-k` is expected here because the AP uses a self-signed certificate.
   If this fails, the problem is network/AP-side, not the web UI.
5. Run the CLI diagnosis for a structured view:

   ```sh
   ./ap515-webui -once
   ```

   Its JSON output reports connectivity, login, and current AP state.

---

## Login failed

**Cause:** The credentials the server presents to the AP do not match the
credentials configured on the AP. Either `AP515_ADMIN_PASSWORD` differs from
the AP's admin password, or `AP515_AP_USER` is not the AP's admin user
(default: `admin`).

**Fix:**

1. Confirm `AP515_AP_USER` is the correct AP admin user (usually `admin`).
2. Confirm `AP515_ADMIN_PASSWORD` matches the password set on the AP.
   - In the homelab setup, the managed value is the sops secret
     `radius/ap515-admin-pw` (used by the `lucy.services.ap515` deployment).
     It must match the password actually set on the AP — a freshly rotated
     sops secret that was never applied to the AP will fail login.
   - Set a known admin password on the AP once (via its own admin
     interface). This is the same prerequisite as for
     `lucy.services.ap515`'s `ap515-apply`: both automation paths log in
     with the same credentials, so once login works for one, it works
     for the other.
3. After fixing the env file, restart the service and re-check with
   `./ap515-webui -once` (ensure it picks up the same env file, e.g. via
   `--env-file` / `EnvironmentFile` as configured) or `curl`-test the AP
   login path from the host.

Note: the admin password is never logged — if you suspect it leaked
(database dumps, screenshots, shared env files), rotate it on the AP and
in sops/env instead of trusting it.

---

## Apply fails verification: "ESSID missing"

**Cause:** After pushing a config, the server re-reads the AP and an expected
SSID is not present. Typically the AP rejected a partial/invalid config, or
an SSID containing spaces was not quoted correctly and got truncated or
rejected by the AP's CLI parsing.

**Fix:**

1. Look at the raw AP `show` output attached to the error / shown in the
   apply history. That is ground truth for what the AP actually accepted —
   compare it with the desired state sent.
2. Check SSIDs with spaces carefully (e.g. `"AP-solut Vodka"` in
   `examples/desired.example.json`): quoting must survive both the JSON
   desired-state file and the command sent to the AP. If the AP shows a
   truncated first word, fix the quoting rather than renaming the SSID.
3. If only *some* SSIDs are missing, suspect a rejected partial config:
   re-apply the full desired state and inspect the AP's response for the
   specific SSID that failed (invalid encryption settings, channel/regdomain
   constraints, etc. are reported there).
4. Do not "fix" this by editing firewall rules: the module edits SSIDs
   in place on the AP and firewall rules must remain untouched. If a
   firewall change seems necessary, stop and review the AP config first —
   unexpected firewall edits are a side effect to avoid, not a remedy for
   a missing ESSID.

---

## Missing PSK error at apply (or missing RADIUS secret)

**Symptom:** Apply aborts before/without touching the AP with an error like
`PSK missing for SSID <i>`, even though the SSID is configured as encrypted.

**Cause:** An SSID has `passphraseSet=true` in the desired config, but the
corresponding secret environment variable is not set on the server:

- `AP515_PSK_<i>` — where `<i>` is the **index of the SSID in the desired
  config** (1-based position in the SSID list). See the example env file:
  `AP515_PSK_1=` corresponds to SSID index 1 (`"AP-solut Vodka"` in the
  example desired config). Indexes do not shift based on encryption — an
  encrypted SSID at position 3 needs `AP515_PSK_3`, even if it is the first
  encrypted one.
- Analogously, `AP515_RADIUS_SECRET` must be set when a RADIUS-authenticated
  SSID is part of the desired config; its absence produces the same class of
  pre-network error (apply refuses to start rather than pushing a config
  with an empty secret).

**Fix:**

1. Add/set `AP515_PSK_<i>=...` for every encrypted SSID, using the SSID's
   position index. Keep the env file at `0600 root:root` — it holds WLAN
   passphrases.
2. Set `AP515_RADIUS_SECRET=...` if any SSID uses RADIUS.
3. Restart the service so it re-reads the env file, then apply again.
4. Never paste real PSKs/RADIUS secrets into issues, screenshots, or chat;
   if one was exposed, rotate it on the AP and in the env file.

---

## 401 unauthorized loops in the browser

**Symptom:** The UI keeps returning `401`, prompts repeatedly, or API calls
fail while the page shell itself loads.

**Cause:** `AP515_TOKEN` is set on the server, but the browser has no token
or the wrong one. The token is stored per tab in `sessionStorage`, so a new
tab/window, a cleared session, or a token changed on the server all look
like "logged out again".

**Fix:**

1. Use the UI's **Token** button and enter the exact token configured as
   `AP515_TOKEN` on the server. It is then kept in `sessionStorage` for
   that tab.
2. If the token was rotated on the server, re-enter it — the old
   `sessionStorage` value will keep failing with 401.
3. Decide deliberately whether a token is wanted at all: empty
   `AP515_TOKEN` disables token auth (acceptable when a TLS/authenticating
   proxy such as Caddy + ldap-guard sits in front). Setting it on the
   server but not in the browser is the usual cause of loops.
4. For API calls with `curl`, send the token as a header instead:

   ```sh
   curl -H "Authorization: Bearer <token>" http://127.0.0.1:8915/<endpoint>
   ```

   (Adjust host/port to your `AP515_LISTEN`.)

---

## Live updates (SSE) not arriving

**Symptom:** Status/data in the UI only change on manual reload or after
the periodic refresh; the live stream appears dead.

**Cause:** Either a reverse proxy buffers the Server-Sent Events (SSE)
stream, or — when `AP515_TOKEN` is set — the browser's `EventSource`
cannot send the `Authorization` header, so the token-protected SSE
endpoint cannot be used by the browser.

**Fix:**

1. Behind a proxy (Caddy example), disable buffering for the SSE route
   by adding `flush_interval -1`:

   ```caddyfile
   handle /events* {
       reverse_proxy 127.0.0.1:8915 {
           flush_interval -1
       }
   }
   ```

   (Adapt the path to the actual SSE endpoint of your deployment.) Apply
   the same idea to other proxies: streaming/no-buffering must be enabled
   for SSE, otherwise events sit in the proxy buffer.
2. If `AP515_TOKEN` is set, expect this browser limitation: SSE via
   `EventSource` cannot attach the bearer token. The UI falls back to
   polling every ~15s, which still refreshes status and config — so data
   is delayed, not broken. Use no token (proxy-auth deployment) if true
   live push is required.
3. Check the browser console/network tab for SSE connection errors
   (401s, proxy 502s, aborted streams) before debugging the server.

---

## Mock badge shown unexpectedly (or missing)

**Symptom:** The UI shows a "mock"/demo badge although a real AP is
configured — or, conversely, real data appears while mock was intended.

**Cause:** `AP515_MOCK=1` is set in the server's env file (accidentally, or
left over from testing/demo). The value is read at startup.

**Fix:**

1. Check the health endpoint: the `mock` field in `/healthz` reports the
   mode the running server actually uses.

   ```sh
   curl http://127.0.0.1:8915/healthz
   ```

2. If mock is unintended, set `AP515_MOCK=0` (or unset it) in
   `/etc/ap515-webui.env` and restart the service. Changing the env file
   alone has no effect on a running process.
3. If mock *is* intended (demo without AP), the badge is correct — data
   shown is simulated and apply/login checks against a real AP will not
   happen.

---

## State lost / not persisted between restarts

**Symptom:** Desired config or history resets, or changes made in the UI
disappear after a service restart. The server may fall back to defaults.

**Cause:** Usually one of:

- `AP515_STATE_DIR` is not writable by the service user (common with
  systemd `StateDirectory=` mismatches: the directory must exist and be
  owned/writable by the unit's user, e.g. the `DynamicUser=` user).
- `desired.json` in the state directory is corrupt (truncated write,
  manual edit error, disk full). The server then falls back to default
  desired state instead of failing hard — check the journal/history for
  the fallback notice.
- Wrong permissions on the state files: they contain config (and may
  reference secrets), so files are kept `0600`.

**Fix:**

1. Check the state directory and its contents:

   ```sh
   ls -la /var/lib/ap515-webui   # or $AP515_STATE_DIR
   ```

   It must be writable by the service user, files `0600`, directory owned
   by that user (systemd `StateDirectory=ap515-webui` creates it with the
   unit user's ownership — verify the unit actually declares it).
2. Validate `desired.json` parses as JSON and matches the schema in
   `examples/desired.example.json`. If it is corrupt, restore it from
   backup/history or re-enter the desired config in the UI; do not trust
   the silently-loaded defaults after a corruption event.
3. Check the journal for fallback/write errors (see below) — they name
   the failing path/permission.
4. After fixing ownership/permissions, restart and make a small change in
   the UI, then restart again to confirm persistence survives.

---

## Where are the logs?

**Service log (systemd deployment):**

```sh
journalctl -u ap515-webui
journalctl -u ap515-webui -f          # follow
journalctl -u ap515-webui --since today
```

**One-shot diagnosis (any deployment, no server needed):**

```sh
./ap515-webui -once
```

This prints a JSON diagnosis: AP reachability, login result, current AP
state vs. desired state, and the specific error. It is the fastest way to
separate "AP/network" problems from "server/UI" problems — if `-once`
works, the AP side is fine and the issue is in the server environment,
proxy, or browser.

**What is *not* logged:** secrets (admin password, PSKs, RADIUS secret,
token) are never written to the journal, the `-once` output, or the UI
history. If you ever suspect a secret was exposed anyway (e.g. it ended up
in a shared env file, screenshot, or shell history), treat it as
compromised: rotate it on the AP / in sops and update the env file —
do not just look for the log line.

---

## Still stuck?

Collect, in this order, before asking for help:

1. `./ap515-webui -once` output (secrets redacted — it should contain none).
2. `curl -k https://10.8.0.141:4343` result from the server host.
3. `journalctl -u ap515-webui` around the failure.
4. `/healthz` output (check the `mock` field).
5. Browser console errors (for 401/SSE issues).
6. The raw AP `show` output from the failed apply, if applicable.

Note which host each command ran on — "works from my laptop, fails on the
server host" almost always points at firewall/`IPAddressAllow` or a
different env file than expected.
