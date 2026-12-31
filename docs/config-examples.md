# Config examples

Three complete `DesiredConfig` JSON bodies, each valid under the rules in
`internal/ap515/validate.go`. Paste a block verbatim as the body of
`POST /api/render` (or save/apply it as the full desired config — it is a
replacement, not a patch).

## A) Enterprise-only (802.1X)

```json
{
  "radiusServer": {
    "name": "nix2twink-radius",
    "host": "10.8.0.37",
    "port": 1812,
    "acctPort": 1813,
    "timeout": 5,
    "retryCount": 3
  },
  "ssids": [
    {
      "profile": "nix2twink",
      "essid": "nix2twink",
      "enable": true,
      "type": "enterprise",
      "authServer": "nix2twink-radius",
      "rfBand": "all",
      "dot11k": true,
      "dot11v": true,
      "dot11r": false,
      "mdid": 1
    }
  ],
  "radio": {
    "wideBands": [
      "5ghz"
    ],
    "support80mhz": true,
    "support160mhz": false,
    "bandSteering": "prefer-higher-band",
    "airTimeFairness": "default-access",
    "minTxPower": 9,
    "maxTxPower": 127,
    "clientAware": true,
    "scanning": true
  }
}
```

- `radiusServer` is the 802.1X backend at `10.8.0.37` (auth `1812`, accounting
  `1813`, timeout 5s, 3 retries). An `enterprise` SSID must set `authServer`
  (here `nix2twink-radius`, matching `radiusServer.name`).
- Single enterprise SSID on all bands (`rfBand: "all"`), `dot11k`/`dot11v` on,
  `dot11r` off, so `mdid` is unused (it is only checked when `dot11r` is on).
- Radio defaults: only `5ghz` wide band, 80 MHz on / 160 MHz off,
  `prefer-higher-band` steering, TX power 9..127, `clientAware` and `scanning`
  on. `gChannels`/`aChannels` omitted = unset (auto).
- Env prerequisite: the server env `AP515_RADIUS_SECRET` must hold the RADIUS
  shared secret. The secret is never sent in JSON — rendering emits a
  `__AP515_RADIUS_SECRET__` placeholder, substituted server-side on apply.

## B) PSK guest SSID

```json
{
  "radiusServer": {
    "name": "nix2twink-radius",
    "host": "10.8.0.37",
    "port": 1812,
    "acctPort": 1813,
    "timeout": 5,
    "retryCount": 3
  },
  "ssids": [
    {
      "profile": "guest",
      "essid": "guest",
      "enable": true,
      "type": "encrypted",
      "passphraseSet": true,
      "rfBand": "all",
      "dot11k": true,
      "dot11v": true,
      "dot11r": false,
      "mdid": 1
    }
  ],
  "radio": {
    "wideBands": [
      "5ghz"
    ],
    "support80mhz": true,
    "support160mhz": false,
    "bandSteering": "prefer-higher-band",
    "airTimeFairness": "default-access",
    "minTxPower": 9,
    "maxTxPower": 127,
    "clientAware": true,
    "scanning": true
  }
}
```

- `type: "encrypted"` requires `authServer` to be empty/omitted (a non-empty
  value is rejected). `passphraseSet: true` is a flag only — the passphrase
  itself is never sent in JSON.
- Env prerequisite: server env `AP515_PSK_0` must hold the actual passphrase.
  The index is the SSID's position in the `ssids` array (sole entry here, so
  `0`); rendering emits `wpa-passphrase "__AP515_PSK_0__"`, substituted on
  apply.
- `rfBand: "all"` here (allowed values: `"all"`, `"a"`, `"g"`); `dot11r` is
  `false`, so `mdid` is unused.
- Keep the `radiusServer` block even though no SSID uses it: validation
  always requires valid RADIUS fields and the renderer always emits the
  `wlan auth-server …` block (with the `__AP515_RADIUS_SECRET__` placeholder),
  so `AP515_RADIUS_SECRET` must also be set on the server for apply.
- Radio unchanged from the defaults in example A.

## C) 6 GHz / 160 MHz radio

```json
{
  "radiusServer": {
    "name": "nix2twink-radius",
    "host": "10.8.0.37",
    "port": 1812,
    "acctPort": 1813,
    "timeout": 5,
    "retryCount": 3
  },
  "ssids": [
    {
      "profile": "nix2twink",
      "essid": "nix2twink",
      "enable": true,
      "type": "enterprise",
      "authServer": "nix2twink-radius",
      "rfBand": "all",
      "dot11k": true,
      "dot11v": true,
      "dot11r": false,
      "mdid": 1
    }
  ],
  "radio": {
    "wideBands": [
      "24ghz",
      "5ghz",
      "6ghz"
    ],
    "support80mhz": true,
    "support160mhz": true,
    "bandSteering": "prefer-higher-band",
    "airTimeFairness": "default-access",
    "minTxPower": 9,
    "maxTxPower": 127,
    "clientAware": true,
    "scanning": true
  }
}
```

- `wideBands` set to exactly `["24ghz", "5ghz", "6ghz"]` renders as
  `wide-bands all` (any other combination joins the list instead).
- `support160mhz: true` is valid here because 160 MHz requires
  `support80mhz: true` plus a `5ghz`/`6ghz` wide band — both satisfied.
- `gChannels`/`aChannels` are omitted (equivalent to `null`): unset/auto,
  rendering as `no g-channels` / `no a-channels`.
- `bandSteering: "prefer-higher-band"`; the remaining radio fields
  (air-time fairness, TX 9..127, `clientAware`, `scanning`) keep the defaults
  from example A, as do `radiusServer` and the enterprise SSID.

## Validating an example

POST a block to `POST /api/render` to validate and preview the CLI without
contacting the AP: `200` returns `{"cli": "…"}` with secret placeholders,
while `422` lists every validation failure prefixed with its field path
(e.g. `radio.support160MHz: …`). The canonical homelab default remains
`examples/desired.example.json` (one enterprise + one encrypted SSID on
`5ghz` only) — start from it and adapt the fields shown above.
