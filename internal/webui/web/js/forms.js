// Formulare für DesiredConfig (RADIUS-Server und Funk/Radio).
import { el } from "./util.js";

/** Beschriftetes Feld: `label.field > span + input`. */
function field(label, input) {
  const wrap = el("label", "field");
  wrap.append(el("span", "", label), input);
  return wrap;
}

function inputEl(type, name, inputMode) {
  const input = el("input");
  input.type = type;
  if (name) input.name = name;
  if (inputMode) input.inputMode = inputMode;
  return input;
}

export function mountRadiusForm(container, cfg, onChange) {
  container.replaceChildren();
  cfg.radiusServer ??= {};
  const syncers = [];

  const add = (key, label, type, inputMode) => {
    const input = inputEl(type, key, inputMode);
    const isNumber = type === "number";
    const sync = () => {
      input.value = cfg.radiusServer?.[key] ?? "";
    };
    sync();
    syncers.push(sync);
    input.addEventListener("input", () => {
      cfg.radiusServer ??= {};
      cfg.radiusServer[key] = isNumber ? input.valueAsNumber || 0 : input.value;
      onChange?.();
    });
    container.append(field(label, input));
  };

  add("name", "Name", "text");
  add("host", "Host", "text", "url");
  add("port", "Port", "number", "numeric");
  add("acctPort", "Accounting-Port", "number", "numeric");
  add("timeout", "Timeout", "number", "numeric");
  add("retryCount", "Retries", "number", "numeric");

  return {
    refresh() {
      for (const sync of syncers) sync();
    },
  };
}

const BANDS = [
  ["24ghz", "2,4 GHz"],
  ["5ghz", "5 GHz"],
  ["6ghz", "6 GHz"],
];

function parseChannels(text) {
  return String(text ?? "")
    .split(",")
    .map((part) => parseInt(part.trim(), 10))
    .filter((n) => Number.isFinite(n));
}

export function mountRadioForm(container, cfg, onChange) {
  container.replaceChildren();
  cfg.radio ??= {};
  const syncers = [];

  const bind = (input, apply) => {
    const handler = () => {
      apply();
      onChange?.();
    };
    input.addEventListener("input", handler);
    input.addEventListener("change", handler);
  };

  // WideBands: drei Checkboxen, Array in fester Reihenfolge.
  const bandInputs = [];
  const bandBox = el("fieldset", "wide-bands");
  bandBox.append(el("legend", "", "Breite Bänder (WideBands)"));
  for (const [value, label] of BANDS) {
    const input = inputEl("checkbox", "wideBands");
    input.value = value;
    bandInputs.push([value, input]);
    bandBox.append(field(label, input));
  }
  const syncBands = () => {
    const current = cfg.radio?.wideBands || [];
    for (const [value, input] of bandInputs) input.checked = current.includes(value);
  };
  const applyBands = () => {
    cfg.radio ??= {};
    cfg.radio.wideBands = BANDS.map(([value]) => value).filter((value) =>
      bandInputs.find(([v, input]) => v === value)?.[1].checked,
    );
  };
  syncBands();
  syncers.push(syncBands);
  for (const [, input] of bandInputs) bind(input, applyBands);
  container.append(bandBox);

  const checkbox = (key, label) => {
    const input = inputEl("checkbox", key);
    const sync = () => {
      input.checked = Boolean(cfg.radio?.[key]);
    };
    sync();
    syncers.push(sync);
    bind(input, () => {
      cfg.radio ??= {};
      cfg.radio[key] = input.checked;
    });
    container.append(field(label, input));
  };

  const select = (key, label, options) => {
    const input = el("select");
    input.name = key;
    for (const [value, text] of options) {
      const option = el("option", "", text);
      option.value = value;
      input.append(option);
    }
    const sync = () => {
      const value = cfg.radio?.[key];
      input.value = options.some(([v]) => v === value) ? value : options[0]?.[0] ?? "";
    };
    sync();
    syncers.push(sync);
    bind(input, () => {
      cfg.radio ??= {};
      cfg.radio[key] = input.value;
    });
    container.append(field(label, input));
  };

  const number = (key, label) => {
    const input = inputEl("number", key, "numeric");
    const sync = () => {
      input.value = cfg.radio?.[key] ?? "";
    };
    sync();
    syncers.push(sync);
    bind(input, () => {
      cfg.radio ??= {};
      cfg.radio[key] = input.valueAsNumber || 0;
    });
    container.append(field(label, input));
  };

  const channels = (key, label) => {
    const input = inputEl("text", key);
    input.placeholder = "leer = ARM frei";
    const sync = () => {
      const value = cfg.radio?.[key];
      input.value = Array.isArray(value) ? value.join(",") : value ?? "";
    };
    sync();
    syncers.push(sync);
    bind(input, () => {
      cfg.radio ??= {};
      const parsed = parseChannels(input.value);
      cfg.radio[key] = parsed.length ? parsed : undefined;
    });
    container.append(field(label, input));
  };

  checkbox("support80mhz", "80 MHz unterstützen");
  checkbox("support160mhz", "160 MHz unterstützen");
  select("bandSteering", "Band-Steuerung (BandSteering)", [
    ["disable", "Deaktiviert"],
    ["prefer-5ghz", "5 GHz bevorzugt"],
    ["force-5ghz", "5 GHz erzwingen"],
    ["prefer-higher-band", "Höheres Band bevorzugt"],
    ["force-6ghz", "6 GHz erzwingen"],
    ["balance-bands", "Bänder ausgleichen"],
  ]);
  select("airTimeFairness", "AirTime-Fairness", [
    ["default-access", "Standard"],
    ["fair-access", "Fairer Zugriff"],
    ["preferred-access", "Bevorzugter Zugriff"],
  ]);
  number("minTxPower", "Min. Sendeleistung (MinTxPower)");
  number("maxTxPower", "Max. Sendeleistung (MaxTxPower)");
  checkbox("clientAware", "Client-Aware aktiviert");
  checkbox("scanning", "Scannen aktiviert");
  channels("gChannels", "GChannels (2,4-GHz-Kanäle)");
  channels("aChannels", "AChannels (5/6-GHz-Kanäle)");

  return {
    refresh() {
      for (const sync of syncers) sync();
    },
  };
}
