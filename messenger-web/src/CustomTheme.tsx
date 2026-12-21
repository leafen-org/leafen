// "사용자 지정 테마", as Slack's 환경설정 › 모양 has it: "테마 색상" with
// Share (the four colors copied at once), Import (a window to paste them in)
// and a surprise; the four colors, each a pill of its color, its #RRGGBB
// written in place and its pencil opening a picker; the window's gradient,
// and in the light mode the darker sidebar. Shown first are the colors of
// the theme drawn; a color changed makes the theme the reader's own, drawn
// at once and kept on their account (ownColors.ts, palette.ts).
import { useEffect, useState, type CSSProperties } from "react";
import { copyText } from "@leafen/shared-web/copyText";

import { Over } from "./Confirm";
import { ColorPick } from "./ColorPick";
import { colorsText, hexOf, parseColors, suggestion, type Custom } from "./ownColors";
import * as I from "./icons";
import { setMyPref } from "./myPrefs";
import { CUSTOM, drawCustom, drawTheme } from "./palette";
import { Under } from "./Under";
import type { Word, Words } from "./words";
import "./ownTheme.css";

const PARTS: Word[] = ["themeNav", "themeChosen", "themePresence", "themeNotices"];

/** The four colors of the theme drawn now, as Slack shows a theme's own on this tab: its sidebar's, its chosen row's, the presence dot's and the counts'. */
function drawnColors(): Custom["colors"] {
  const read = (name: string) => {
    const probe = document.body.appendChild(document.createElement("i"));
    probe.style.color = `var(${name})`;
    const [r, g, b] = (getComputedStyle(probe).color.match(/[\d.]+/g) ?? ["0", "0", "0"]).map(Number) as [number, number, number];
    probe.remove();
    return `#${[r, g, b].map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`.toUpperCase();
  };
  return [read("--m-avatar"), read("--m-sidebar-selected"), read("--m-present"), read("--m-rail-badge")];
}

/** Makes the reader's own theme of these and keeps it on their account. */
function keepOwn(own: Custom) {
  drawCustom(own);
  drawTheme(CUSTOM);
  void setMyPref("custom_theme", colorsText(own.colors));
  void setMyPref("theme_gradient", own.gradient ? "true" : "");
  void setMyPref("theme_darker_sidebar", own.darker ? "" : "false");
  void setMyPref("theme", CUSTOM);
}

export function CustomTheme({ t, own, light }: { t: Words; own: Custom | null; light: boolean }) {
  const [shown, setShown] = useState<Custom>(() => own ?? { colors: drawnColors(), gradient: false, darker: true });
  useEffect(() => void (own && setShown(own)), [own && colorsText(own.colors), own?.gradient, own?.darker]);
  const [picking, setPicking] = useState<number | null>(null);
  const [copied, setCopied] = useState(false);
  const [importing, setImporting] = useState(false);
  const change = (next: Custom) => (setShown(next), keepOwn(next));
  const paint = (at: number, hex: string) => change({ ...shown, colors: shown.colors.map((one, index) => (index === at ? hex : one)) as Custom["colors"] });
  return (
    <div className="m-custom-theme">
      <h4 className="m-custom-head">{t("themeColors")}</h4>
      <div className="m-custom-tools">
        <button type="button" className="m-custom-tool" onClick={() => void copyText(colorsText(shown.colors)).then((done) => setCopied(done))}>
          <I.Forward size={16} /> {t(copied ? "copied" : "themeShare")}
        </button>
        <button type="button" className="m-custom-tool" onClick={() => setImporting(true)}><I.ArrowUp size={16} /> {t("themeImport")}</button>
        <button type="button" className="m-custom-tool" onClick={() => change({ ...shown, colors: suggestion() })}><I.Sparkle size={16} /> {t("themeSurprise")}</button>
      </div>
      <div className="m-custom-colors">
        {shown.colors.map((hex, at) => (
          <Field key={PARTS[at]} t={t} label={t(PARTS[at]!)} hex={hex} picking={picking === at} onPick={(on) => setPicking(on ? at : null)} onColor={(next) => paint(at, next)} />
        ))}
      </div>
      <label className="m-preferences-choice m-custom-check">
        <input type="checkbox" checked={shown.gradient} onChange={() => change({ ...shown, gradient: !shown.gradient })} />
        <span><strong>{t("themeGradient")}</strong><small>{t("themeGradientHelp")}</small></span>
      </label>
      {light && (
        <label className="m-preferences-choice m-custom-check">
          <input type="checkbox" checked={shown.darker} onChange={() => change({ ...shown, darker: !shown.darker })} />
          <span><strong>{t("themeDarker")}</strong><small>{t("themeDarkerHelp")}</small></span>
        </label>
      )}
      {importing && <ImportTheme t={t} onClose={() => setImporting(false)} onColors={(colors) => (setImporting(false), change({ ...shown, colors }))} />}
    </div>
  );
}

/** One color: a pill of it, its dot, its #RRGGBB to write in, and the pencil that opens the picker. */
function Field(o: { t: Words; label: string; hex: string; picking: boolean; onPick: (on: boolean) => void; onColor: (hex: string) => void }) {
  const [words, setWords] = useState(o.hex);
  useEffect(() => setWords(o.hex), [o.hex]);
  const take = () => {
    const hex = hexOf(words);
    if (hex && hex !== o.hex) o.onColor(hex);
    else setWords(o.hex);
  };
  return (
    <label className="m-custom-field">
      <span className="m-custom-label">{o.label}</span>
      <span className="m-custom-pill m-menu-holder" style={{ "--custom-color": o.hex } as CSSProperties}>
        <span className="m-custom-dot" />
        <input value={words} maxLength={7} spellCheck={false} aria-label={o.label} onChange={(event) => setWords(event.target.value)} onBlur={take}
          onKeyDown={(event) => event.key === "Enter" && take()} />
        <button type="button" className="m-custom-pencil" aria-label={o.t("themePick")} title={o.t("themePick")} aria-expanded={o.picking} onClick={(event) => (event.preventDefault(), o.onPick(!o.picking))}>
          <I.Edit size={16} />
        </button>
        {o.picking && (
          <Under plain label={o.t("themePick")} onClose={() => o.onPick(false)}>
            <ColorPick t={o.t} hex={o.hex} onColor={o.onColor} />
          </Under>
        )}
      </span>
    </label>
  );
}

/** "테마 가져오기": four colors pasted as Slack's theme strings have them, applied. */
function ImportTheme({ t, onClose, onColors }: { t: Words; onClose: () => void; onColors: (colors: Custom["colors"]) => void }) {
  const [words, setWords] = useState("");
  const [wrong, setWrong] = useState(false);
  const apply = () => {
    const colors = parseColors(words);
    if (colors) onColors(colors);
    else setWrong(true);
  };
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-custom-import" role="dialog" aria-label={t("themeImportTitle")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), apply())}>
        <div className="m-dialog-head">
          <h2>{t("themeImportTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={20} /></button>
        </div>
        <label className="m-field-label" htmlFor="m-custom-import-words">{t("themeImportLabel")}</label>
        <textarea id="m-custom-import-words" autoFocus rows={3} value={words} placeholder={t("themeImportExample")} aria-invalid={wrong}
          onChange={(event) => (setWords(event.target.value), setWrong(false))} />
        <p className={wrong ? "m-field-error" : "m-field-help"}>{t(wrong ? "themeImportWrong" : "themeImportHelp")}</p>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!words.trim()}>{t("themeImportApply")}</button>
        </div>
      </form>
    </Over>
  );
}
