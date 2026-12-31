// Konfigurations-Editor: Radius-/Funkformulare, SSID-Karten, Speichern, CLI-Vorschau.
// `work` ist die lokale Arbeitskopie; Änderungen werden nach `state.desired`
// gespiegelt (für die Anwenden-Ansicht) und lösen die Vorschau aus.
import { el, esc, qs } from "./util.js";
import { get, set } from "./state.js";
import { putConfig } from "./api.js";
import { mountRadiusForm, mountRadioForm } from "./forms.js";
import { mountPreview } from "./preview.js";

let mounted = false;
let work = null;
let preview = null;

export function isEditorMounted() {
  return mounted;
}

// Textfeld mit Beschriftung.
function textField(label, value, onInput) {
  const wrap = el("label", "field");
  wrap.append(el("span", null, label));
  const input = el("input");
  input.type = "text";
  input.value = value ?? "";
  input.addEventListener("input", () => onInput(input.value));
  wrap.append(input);
  return { wrap, input };
}

// Zahlenfeld (z. B. MDID); Deaktivierung steuert der Aufrufer über `input`.
function numberField(label, value, onChange) {
  const wrap = el("label", "field");
  wrap.append(el("span", null, label));
  const input = el("input");
  input.type = "number";
  input.value = value ?? "";
  input.addEventListener("change", () => onChange(input.value));
  wrap.append(input);
  return { wrap, input };
}

// Auswahlfeld; options: [Wert, Beschriftung][].
function selectField(label, options, value, onChange) {
  const wrap = el("label", "field");
  wrap.append(el("span", null, label));
  const select = el("select");
  for (const [val, text] of options) {
    const opt = el("option", null, text);
    opt.value = val;
    opt.selected = val === value;
    select.append(opt);
  }
  select.addEventListener("change", () => onChange(select.value));
  wrap.append(select);
  return { wrap, select };
}

// Kontrollkästchen mit Text dahinter.
function checkField(label, checked, onChange) {
  const wrap = el("label", "field");
  const input = el("input");
  input.type = "checkbox";
  input.checked = !!checked;
  input.addEventListener("change", () => onChange(input.checked));
  wrap.append(input, document.createTextNode(label));
  return { wrap, input };
}

// SSID-Karten neu zeichnen (u. a. nach Hinzufügen/Löschen).
function renderSSIDs(listEl, work, onChange) {
  if (!listEl) return;
  listEl.replaceChildren();
  work.ssids.forEach((s, i) => {
    const card = el("div", "ssid-card");
    const title = el("span", "ssid-name");
    const setTitle = () => {
      title.innerHTML = `SSID ${i + 1}: ${esc(s.essid || s.profile || "")}`;
    };
    setTitle();

    const del = el("button", "btn btn-danger", "Entfernen");
    del.type = "button";
    del.addEventListener("click", () => {
      work.ssids.splice(i, 1);
      renderSSIDs(listEl, work, onChange);
      onChange();
    });
    card.append(title, del);

    card.append(
      textField("Profile", s.profile, (v) => {
        s.profile = v;
        setTitle();
        onChange();
      }).wrap,
      textField("ESSID", s.essid, (v) => {
        s.essid = v;
        setTitle();
        onChange();
      }).wrap,
      checkField("Aktiv", s.enable, (v) => {
        s.enable = v;
        onChange();
      }).wrap,
    );

    // Auth-Server ist nur bei Enterprise (802.1X) relevant.
    const auth = textField("Auth-Server", s.authServer, (v) => {
      s.authServer = v;
      onChange();
    });
    auth.input.disabled = s.type !== "enterprise";
    const typeSel = selectField(
      "Typ",
      [
        ["enterprise", "Enterprise (802.1X)"],
        ["encrypted", "PSK (verschlüsselt)"],
      ],
      s.type,
      (v) => {
        s.type = v;
        auth.input.disabled = v !== "enterprise";
        onChange();
      },
    );
    card.append(
      typeSel.wrap,
      auth.wrap,
      checkField(`PSK serverseitig gesetzt (AP515_PSK_${i})`, s.passphraseSet, (v) => {
        s.passphraseSet = v;
        onChange();
      }).wrap,
      selectField(
        "RF-Band",
        [
          ["all", "Alle"],
          ["a", "a (5 GHz)"],
          ["g", "g (2,4 GHz)"],
        ],
        s.rfBand,
        (v) => {
          s.rfBand = v;
          onChange();
        },
      ).wrap,
      checkField("Dot11k", s.dot11k, (v) => {
        s.dot11k = v;
        onChange();
      }).wrap,
      checkField("Dot11v", s.dot11v, (v) => {
        s.dot11v = v;
        onChange();
      }).wrap,
    );

    // MDID ist nur bei Dot11r aktiv.
    const mdid = numberField("MDID", s.mdid, (v) => {
      const n = parseInt(v, 10);
      s.mdid = Number.isNaN(n) ? 0 : n;
      onChange();
    });
    mdid.input.disabled = !s.dot11r;
    card.append(
      checkField("Dot11r", s.dot11r, (v) => {
        s.dot11r = v;
        mdid.input.disabled = !v;
        onChange();
      }).wrap,
      mdid.wrap,
    );

    listEl.append(card);
  });
}

export function mountEditor() {
  if (mounted) return true;
  const cfg = get().desired;
  if (!cfg) return false;
  mounted = true;

  work = structuredClone(cfg);
  if (!Array.isArray(work.ssids)) work.ssids = [];

  // Änderung: Arbeitskopie in den Store spiegeln + Vorschau aktualisieren.
  const onChange = () => {
    set({ desired: structuredClone(work) });
    preview?.queue();
  };

  mountRadiusForm(qs("#radius-form"), work, onChange);
  mountRadioForm(qs("#radio-form"), work, onChange);

  preview = mountPreview(() => work);
  const listEl = qs("#ssid-list");
  renderSSIDs(listEl, work, onChange);
  preview?.refresh();

  qs("#ssid-add-btn")?.addEventListener("click", () => {
    work.ssids.push({
      profile: "neue-ssid",
      essid: "neue-ssid",
      enable: true,
      type: "enterprise",
      authServer: work.radiusServer?.name ?? "",
      rfBand: "all",
      dot11k: true,
      dot11v: true,
      dot11r: false,
      mdid: 1,
    });
    renderSSIDs(listEl, work, onChange);
    onChange();
  });

  qs("#btn-save-config")?.addEventListener("click", async () => {
    const msg = qs("#config-msg");
    if (msg) {
      msg.textContent = "Speichern…";
      msg.className = "msg";
    }
    try {
      await putConfig(work);
      set({ desired: structuredClone(work), stored: true });
      if (msg) {
        msg.textContent = "✓ Gespeichert. Mit „Anwenden“ auf den AP pushen.";
        msg.className = "msg msg-ok";
      }
    } catch (e) {
      if (msg) {
        msg.textContent = e?.message || String(e);
        msg.className = "msg msg-err";
      }
    }
  });

  return true;
}
