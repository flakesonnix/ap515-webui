// Diagramme auf Canvas 2D zeichnen.

const PALETTE = ["#ffb454", "#7cc4ff", "#3fb97c", "#f0564f", "#c792ea"];
const SCHRIFT = "12px system-ui";
const TEXTFARBE = "#dbe4f3";
const SPURFARBE = "rgba(255, 255, 255, 0.06)";
const AKZENT = "#ffb454";

function endlicheZahl(wert, fallback) {
  const zahl = Number(wert);
  return Number.isFinite(zahl) ? zahl : fallback;
}

function hexZuRgba(hex, alpha) {
  if (typeof hex !== "string") return null;
  let text = hex.trim().replace(/^#/, "");
  if (/^[0-9a-f]{3}$/i.test(text)) {
    text = [...text].map((zeichen) => zeichen + zeichen).join("");
  }
  if (!/^[0-9a-f]{6}$/i.test(text)) return null;
  const nummer = Number.parseInt(text, 16);
  return `rgba(${(nummer >> 16) & 255}, ${(nummer >> 8) & 255}, ${nummer & 255}, ${alpha})`;
}

// Canvas auf CSS-Größe und Gerätepixelverhältnis vorbereiten.
function bereiteCanvas(canvas, cssHoehe) {
  if (!canvas || typeof canvas.getContext !== "function") return null;

  let ctx;
  try {
    ctx = canvas.getContext("2d");
  } catch {
    return null;
  }
  if (!ctx) return null;

  const dpr = Number(globalThis.devicePixelRatio) || 1;
  let cssBreite = Number(canvas.clientWidth || canvas.offsetWidth) || 0;
  if (!(cssBreite > 0)) {
    const rohBreite = Number(canvas.width) || 600;
    cssBreite = rohBreite / dpr;
  }
  if (!(cssBreite > 0) || !Number.isFinite(cssBreite)) cssBreite = 600;

  try {
    canvas.width = Math.max(1, Math.round(cssBreite * dpr));
    canvas.height = Math.max(1, Math.round(cssHoehe * dpr));
  } catch {
    return null;
  }

  if (canvas.style && typeof canvas.style === "object") {
    try {
      canvas.style.height = `${cssHoehe}px`;
    } catch {
      // Stil ist optional, das Zeichnen geht trotzdem weiter.
    }
  }

  if (typeof ctx.scale === "function") ctx.scale(dpr, dpr);
  return { ctx, cssBreite };
}

function fuelleGerundet(ctx, x, y, breite, hoehe, radius) {
  if (!(breite > 0) || !(hoehe > 0)) return;
  if (
    typeof ctx.roundRect === "function" &&
    typeof ctx.beginPath === "function" &&
    typeof ctx.fill === "function"
  ) {
    ctx.beginPath();
    ctx.roundRect(x, y, breite, hoehe, radius);
    ctx.fill();
  } else if (typeof ctx.fillRect === "function") {
    ctx.fillRect(x, y, breite, hoehe);
  }
}

function formatiereWert(wert, einheit) {
  if (!Number.isFinite(wert)) return "–";
  const text = wert.toLocaleString("de-DE", { maximumFractionDigits: 2 });
  return einheit ? `${text}${einheit}` : text;
}

function zeichneText(ctx, text, x, y, ausrichtung, maxBreite = 0) {
  if (typeof ctx.fillText !== "function") return;
  ctx.textAlign = ausrichtung;
  if (maxBreite > 0) {
    ctx.fillText(text, x, y, maxBreite);
  } else {
    ctx.fillText(text, x, y);
  }
}

export function drawHBarChart(canvas, rows, opts = {}) {
  if (!canvas) return;

  const optionen = opts && typeof opts === "object" ? opts : {};
  const daten = Array.isArray(rows) ? rows : [];
  const cssHoehe = daten.length ? daten.length * 26 + 10 : 48;

  const vorbereitung = bereiteCanvas(canvas, cssHoehe);
  if (!vorbereitung) return;
  const { ctx, cssBreite } = vorbereitung;

  ctx.font = SCHRIFT;
  ctx.fillStyle = TEXTFARBE;
  ctx.textBaseline = "middle";

  if (!daten.length) {
    zeichneText(ctx, "keine Daten", cssBreite / 2, cssHoehe / 2, "center");
    return;
  }

  const labelBreite = 140;
  const wertBreite = cssBreite < 340 ? 58 : 84;
  const balkenBreite = Math.max(0, cssBreite - labelBreite - wertBreite);
  const einheit = optionen.unit == null ? "" : String(optionen.unit);
  const min = endlicheZahl(optionen.min, 0);

  let autoMax = min;
  for (const zeile of daten) {
    const wert = Number(zeile?.value);
    if (Number.isFinite(wert)) autoMax = Math.max(autoMax, wert);
  }

  let max =
    optionen.max == null ? autoMax : endlicheZahl(optionen.max, autoMax);
  if (!(max > min)) max = autoMax > min ? autoMax : min + 1;
  const spanne = max - min;

  daten.forEach((zeile, index) => {
    const eintrag = zeile && typeof zeile === "object" ? zeile : {};
    const label = eintrag.label == null ? "" : String(eintrag.label);
    const rohWert = Number(eintrag.value);
    const wert = Number.isFinite(rohWert) ? rohWert : 0;
    const farbe =
      typeof eintrag.color === "string" && eintrag.color
        ? eintrag.color
        : PALETTE[index % PALETTE.length];

    const y = index * 26 + 5;
    const balkenHoehe = 16;
    const mitteY = y + balkenHoehe / 2;
    const anteil = Math.min(1, Math.max(0, (wert - min) / spanne));

    zeichneText(ctx, label, 0, mitteY, "left", Math.max(0, labelBreite - 8));

    ctx.fillStyle = SPURFARBE;
    fuelleGerundet(ctx, labelBreite, y, balkenBreite, balkenHoehe, 4);

    ctx.fillStyle = farbe;
    fuelleGerundet(
      ctx,
      labelBreite,
      y,
      balkenBreite * anteil,
      balkenHoehe,
      4,
    );

    ctx.fillStyle = TEXTFARBE;
    zeichneText(
      ctx,
      formatiereWert(rohWert, einheit),
      cssBreite,
      mitteY,
      "right",
      Math.max(0, wertBreite - 4),
    );
  });
}

export function drawSparkline(canvas, values, opts = {}) {
  if (!canvas) return;

  const optionen = opts && typeof opts === "object" ? opts : {};
  const werte = (Array.isArray(values) ? values : [])
    .map((wert) => Number(wert))
    .filter((wert) => Number.isFinite(wert));

  const wunschHoehe = Number(optionen.height);
  const clientHoehe = Number(canvas.clientHeight || canvas.offsetHeight) || 0;
  const cssHoehe =
    Number.isFinite(wunschHoehe) && wunschHoehe > 0
      ? wunschHoehe
      : clientHoehe > 0
        ? clientHoehe
        : 84;

  const vorbereitung = bereiteCanvas(canvas, cssHoehe);
  if (!vorbereitung) return;
  const { ctx, cssBreite } = vorbereitung;

  ctx.font = SCHRIFT;
  ctx.fillStyle = TEXTFARBE;
  ctx.textBaseline = "middle";

  if (werte.length < 2) {
    const hinweis = werte.length === 1 ? "nicht genug Daten" : "keine Daten";
    zeichneText(ctx, hinweis, cssBreite / 2, cssHoehe / 2, "center");
    return;
  }

  let rohMin = werte[0];
  let rohMax = werte[0];
  for (const wert of werte) {
    rohMin = Math.min(rohMin, wert);
    rohMax = Math.max(rohMax, wert);
  }

  const rohSpanne = rohMax - rohMin;
  const aufschlag =
    rohSpanne > 0 ? rohSpanne * 0.15 : Math.abs(rohMax) * 0.1 || 1;
  const minOption = optionen.min == null ? null : endlicheZahl(optionen.min, null);
  const maxOption = optionen.max == null ? null : endlicheZahl(optionen.max, null);
  let min = minOption ?? rohMin - aufschlag;
  let max = maxOption ?? rohMax + aufschlag;
  if (!(max > min)) {
    const mitte = (min + max) / 2 || 0;
    min = mitte - 1;
    max = mitte + 1;
  }

  const padX = cssBreite > 40 ? 6 : 2;
  const padY = cssHoehe > 32 ? 8 : 3;
  const plotBreite = Math.max(0, cssBreite - padX * 2);
  const plotHoehe = Math.max(0, cssHoehe - padY * 2);
  const spanne = max - min;
  const farbe =
    typeof optionen.color === "string" && optionen.color
      ? optionen.color
      : AKZENT;

  const punkte = werte.map((wert, index) => ({
    x: padX + (index * plotBreite) / (werte.length - 1),
    y: padY + (1 - (wert - min) / spanne) * plotHoehe,
  }));

  // Fläche unter der Linie.
  ctx.beginPath();
  ctx.moveTo(punkte[0].x, punkte[0].y);
  for (const punkt of punkte.slice(1)) ctx.lineTo(punkt.x, punkt.y);
  ctx.lineTo(punkte[punkte.length - 1].x, padY + plotHoehe);
  ctx.lineTo(punkte[0].x, padY + plotHoehe);
  ctx.closePath();

  let fuellung = null;
  if (typeof ctx.createLinearGradient === "function") {
    try {
      const verlauf = ctx.createLinearGradient(0, padY, 0, padY + plotHoehe);
      if (verlauf && typeof verlauf.addColorStop === "function") {
        verlauf.addColorStop(0, hexZuRgba(farbe, 0.35) ?? farbe);
        verlauf.addColorStop(1, hexZuRgba(farbe, 0) ?? "transparent");
        fuellung = verlauf;
      }
    } catch {
      fuellung = null;
    }
  }

  if (fuellung) {
    ctx.fillStyle = fuellung;
  } else {
    ctx.fillStyle = farbe;
    try {
      ctx.globalAlpha = 0.22;
    } catch {
      // Deckkraft ist optional.
    }
  }
  ctx.fill();
  if (!fuellung) {
    try {
      ctx.globalAlpha = 1;
    } catch {
      // Deckkraft ist optional.
    }
  }

  // Linie darüber zeichnen.
  ctx.beginPath();
  ctx.moveTo(punkte[0].x, punkte[0].y);
  for (const punkt of punkte.slice(1)) ctx.lineTo(punkt.x, punkt.y);
  ctx.strokeStyle = farbe;
  ctx.lineWidth = 2;
  ctx.lineJoin = "round";
  ctx.lineCap = "round";
  ctx.stroke();

  // Letzten Wert markieren.
  const letzter = punkte[punkte.length - 1];
  if (typeof ctx.arc === "function" && typeof ctx.beginPath === "function") {
    ctx.beginPath();
    ctx.arc(letzter.x, letzter.y, 3, 0, Math.PI * 2);
    ctx.fillStyle = farbe;
    ctx.fill();
  }
}
