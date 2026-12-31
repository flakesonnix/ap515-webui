# curl examples — ap515-webui API

Copy-paste recipes. Defaults assume the server is listening locally:

```bash
export BASE=http://127.0.0.1:8915
```

> **Token variant:** if the server requires a token, add this header to any
> `curl` below (set `AP515_TOKEN` first):
>
> ```bash
> export AP515_TOKEN='…'
> curl -H "X-AP515-Token: $AP515_TOKEN" "$BASE/api/status"
> ```

> [!WARNING]
> **Apply (items 6–7) changes the real AP** — unless the server was started
> in mock mode (`AP515_MOCK=1`). Only apply when you intend to push config
> to the device.

## 1. Health check

Liveness probe — confirms the HTTP server is up.

```bash
curl $BASE/healthz
```

Expected: success response indicating the service is healthy (e.g. an `ok`/`status` field).

## 2. Status

Fetch reachability and config drift; the `jq` filter extracts the two key fields.

```bash
curl $BASE/api/status | jq '{reachable, drift}'
# (.reachable / .drift)
```

Expected key fields: `.reachable` (AP reachable over the wire), `.drift` (stored/desired config vs. device state).

## 3. Show version via API

Run a read-only `show` command on the AP through the API.

```bash
curl -X POST -H 'Content-Type: application/json' -d '{"cmd":"show version"}' $BASE/api/show
```

Expected key fields: the command `output`/`result` text returned by the device (e.g. firmware/version banner).

## 4. Render current stored/default CLI

Render the CLI for the currently stored (or default) config without applying it.

```bash
curl -X POST -d '{}' $BASE/api/render
```

Expected key fields: the rendered CLI text for the stored/default config.

## 5. Save desired config from file

Store a desired-state JSON file as the target config (does not apply it yet).

```bash
curl -X PUT --data @examples/desired.example.json $BASE/api/config
```

Expected: success acknowledgement that the desired config was saved.

## 6. Apply stored config

Push the currently stored config to the AP.

```bash
curl -X POST -d '{}' $BASE/api/apply
```

Expected key fields: success/`applied` result from the device.

> [!WARNING] This changes the real AP (mock only if the server runs with `AP515_MOCK=1`).

## 7. Apply with explicit file

Save *and* apply the config from a file in one request.

```bash
curl -X POST --data @examples/desired.example.json $BASE/api/apply
```

Expected key fields: success/`applied` result from the device.

> [!WARNING] This changes the real AP (mock only if the server runs with `AP515_MOCK=1`).

## 8. History (last 20)

Fetch the most recent audit/history entries.

```bash
curl "$BASE/api/history?limit=20"
```

Expected key fields: a list of history entries (latest first), respecting `limit=20`.

## 9. Diagnostics without a server

Run a one-shot diagnostic locally instead of querying the HTTP API.

```bash
./ap515-webui -once
# mock device (no real AP contacted):
AP515_MOCK=1 ./ap515-webui -once
```

Expected: diagnostic output printed to stdout in a single run (process exits; no server needed). With `AP515_MOCK=1`, results come from the mock device.
