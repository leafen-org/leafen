// The palette a colour is picked in: a row of greys, one of plain colours, and
// each of those lighter and darker under it.
import { useRef, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { fileTheme } from "./fileTheme";
import type { Gradient } from "./types";
import { labelled } from "../joined";

/** The palette: a row of greys, one of plain colours, three lighter and three darker. */
const rows = [
  "000000 434343 666666 999999 B7B7B7 CCCCCC D9D9D9 EFEFEF F3F3F3 FFFFFF".split(" "),
  "980000 FF0000 FF9900 FFFF00 00FF00 00FFFF 4A86E8 0000FF 9900FF FF00FF".split(" "),
  "E6B8AF F4CCCC FCE5CD FFF2CC D9EAD3 D0E0E3 C9DAF8 CFE2F3 D9D2E9 EAD1DC".split(" "),
  "DD7E6B EA9999 F9CB9C FFE599 B6D7A8 A2C4C9 A4C2F4 9FC5E8 B4A7D6 D5A6BD".split(" "),
  "CC4125 E06666 F6B26B FFD966 93C47D 76A5AF 6D9EEB 6FA8DC 8E7CC3 C27BA0".split(" "),
  "A61C00 CC0000 E69138 F1C232 6AA84F 45818E 3C78D8 3D85C6 674EA7 A64D79".split(" "),
  "85200C 990000 B45F06 BF9000 38761D 134F5C 1155CC 0B5394 351C75 741B47".split(" "),
  "5B0F00 660000 783F04 7F6000 274E13 0C343D 1C4587 073763 20124D 4C1130".split(" "),
];

/**
 * The gradients under the Gradient tab, light to dark, each drawn along (linear, top to foot) and
 * from the middle (radial): greys, light colours and dark ones, seven of each, with the name of its
 * colour.
 */
const gradients: [string, string, number][] = [
  ["4D4D4D", "000000", 0], ["696969", "1D1D1D", 21], ["8C8C8C", "404040", 22], ["BFBFBF", "737373", 23], ["DDDDDD", "919191", 24], ["F2F2F2", "A6A6A6", 5], ["FFFFFF", "B3B3B3", 9],
  ["F5D0D0", "D96868", 41], ["FDECDB", "F0AA63", 42], ["FFF6DB", "FAD15C", 43], ["DCECD5", "92BC81", 44], ["DFEAFB", "6E9CE7", 46], ["D4E5F5", "70A4D5", 47], ["DBD4EB", "9080BB", 48],
  ["DB0000", "540303", 61], ["F48108", "703D08", 62], ["FFC102", "795C04", 63], ["51AB2A", "203E13", 64], ["3176EE", "113D8A", 66], ["1076D2", "093053", 67], ["4D29AA", "1E123D", 68],
];

/** A theme colour's gradient as it is drawn: lighter at the top, darker at the foot. */
function shadesOf(colour: string): [string, string] {
  const [r, g, b] = [0, 2, 4].map((at) => parseInt(colour.slice(at, at + 2), 16) / 255);
  const [most, least] = [Math.max(r, g, b), Math.min(r, g, b)];
  const light = (most + least) / 2;
  const chroma = most - least;
  const saturation = chroma === 0 ? 0 : chroma / (1 - Math.abs(2 * light - 1));
  const hue = chroma === 0 ? 0 : most === r ? 60 * (((g - b) / chroma + 6) % 6) : most === g ? 60 * ((b - r) / chroma + 2) : 60 * ((r - g) / chroma + 4);
  return [hex(hue, saturation * 100, Math.min(100, Math.max(26, light * 100 + 13))), hex(hue, saturation * 90, Math.max(0.4, light * 100 - 12.5))];
}

/** A colour as the engines take one, RRGGBB, of its hue (0–360), saturation and lightness (0–100). */
function hex(hue: number, saturation: number, light: number): string {
  const [s, l] = [saturation / 100, light / 100];
  const part = (n: number) => {
    const k = (n + hue / 30) % 12;
    const value = l - s * Math.min(l, 1 - l) * Math.max(-1, Math.min(k - 3, 9 - k, 1));
    return Math.round(value * 255).toString(16).padStart(2, "0");
  };
  return `${part(0)}${part(8)}${part(4)}`.toUpperCase();
}

/** Each colour's name, in the order of the palette: a word of the screens' for each, whole, as no language counts shades by putting its words together as another does. */
const names = `
  black darkGray4 darkGray3 darkGray2 darkGray1 gray lightGray1 lightGray2 lightGray3 white
  redBerry red orange yellow green cyan cornflowerBlue blue purple magenta
  lightRedBerry3 lightRed3 lightOrange3 lightYellow3 lightGreen3 lightCyan3 lightCornflowerBlue3 lightBlue3 lightPurple3 lightMagenta3
  lightRedBerry2 lightRed2 lightOrange2 lightYellow2 lightGreen2 lightCyan2 lightCornflowerBlue2 lightBlue2 lightPurple2 lightMagenta2
  lightRedBerry1 lightRed1 lightOrange1 lightYellow1 lightGreen1 lightCyan1 lightCornflowerBlue1 lightBlue1 lightPurple1 lightMagenta1
  darkRedBerry1 darkRed1 darkOrange1 darkYellow1 darkGreen1 darkCyan1 darkCornflowerBlue1 darkBlue1 darkPurple1 darkMagenta1
  darkRedBerry2 darkRed2 darkOrange2 darkYellow2 darkGreen2 darkCyan2 darkCornflowerBlue2 darkBlue2 darkPurple2 darkMagenta2
  darkRedBerry3 darkRed3 darkOrange3 darkYellow3 darkGreen3 darkCyan3 darkCornflowerBlue3 darkBlue3 darkPurple3 darkMagenta3
`.trim().split(/\s+/u);
const nameOf = (at: number) => t(`colour.name.${names[at]}` as MessageKey);

const keptOwn = "leafen:office:customColours";
/** The colours the person made their own, newest first, in the Custom row. */
function ownColours(): string[] {
  try {
    const kept = JSON.parse(window.localStorage.getItem(keptOwn) ?? "[]") as unknown;
    return Array.isArray(kept) ? kept.filter((one): one is string => typeof one === "string" && /^[0-9A-F]{6}$/u.test(one)).slice(0, 8) : [];
  } catch {
    return [];
  }
}
const keepOwn = (colour: string) => window.localStorage.setItem(keptOwn, JSON.stringify([colour, ...ownColours().filter((one) => one !== colour)].slice(0, 8)));

export function Colours({ none, noneLast, current, theme, gradient, onPick }: {
  none?: MessageKey; noneLast?: boolean; current?: string | null; theme?: "sheets" | "slides";
  gradient?: (gradient: Gradient) => void; onPick: (colour: string | null) => void;
}) {
  const [tab, setTab] = useState<"solid" | "gradient">("solid");
  const themed = theme ? fileTheme() : null;
  // A sheet shows its dark and light text and six accents; a slide its two darks, two lights and six accents.
  const themeColours = themed ? (theme === "sheets" ? [themed.colours[0], themed.colours[1], ...themed.colours.slice(4)] : themed.colours) : [];
  // The current colour is checked in the palette's own colours, not again in the theme's.
  const swatch = (colour: string, name: string, key: string = colour, marked = true) => (
    <button key={key} type="button" className={marked && colour === current ? "on" : undefined} style={{ background: `#${colour}` }} aria-label={name} title={name}
      aria-pressed={marked && colour === current} onClick={() => onPick(colour)} />
  );
  const themeRow = themed && (
    <div className="colour-own">
      <span>{theme === "slides" ? themed.name.toUpperCase() : t("colour.own")}</span>
      <div className="colour-row">{themeColours.map((colour, at) => swatch(colour, `#${colour}`, `${at}`, false))}</div>
    </div>
  );
  const noneLine = none && <button type="button" className={noneLast ? "colour-none last" : "colour-none"} onClick={() => onPick(null)}>{t(none)}</button>;
  const [own] = useState(ownColours);
  const picker = useRef<HTMLInputElement>(null);
  const made = (colour: string) => (keepOwn(colour), onPick(colour));
  // The screen's own dropper, where the browser has one (EyeDropper).
  const dropper = (window as unknown as { EyeDropper?: new () => { open: () => Promise<{ sRGBHex: string }> } }).EyeDropper;
  const tabs = gradient && (
    <div className="colour-tabs" role="tablist">
      {(["solid", "gradient"] as const).map((one) => (
        <button key={one} type="button" role="tab" aria-selected={tab === one} onClick={() => setTab(one)}>{t(one === "solid" ? "colour.solid" : "colour.gradient")}</button>
      ))}
    </div>
  );
  if (gradient && tab === "gradient") {
    // Seven of a kind in a row, drawn along and then from the middle.
    const both = (shades: [string, string, string][]) => (["linear", "radial"] as const).map((kind) => (
      <div key={kind} className="colour-row">
        {shades.map(([light, dark, name], at) => {
          const label = t(kind === "linear" ? "colour.linearNamed" : "colour.radialNamed", { name });
          const background = kind === "linear" ? `linear-gradient(#${light}, #${dark})` : `radial-gradient(circle, #${light}, #${dark})`;
          return (
            <button key={at} type="button" style={{ background }} aria-label={label} title={label}
              onClick={() => gradient(kind === "linear" ? { stops: [[0, light], [1, dark]], kind, angle: 90 } : { stops: [[0, light], [1, dark]], kind, focus: [0.5, 0.5, 0.5, 0.5] })} />
          );
        })}
      </div>
    ));
    const themeShades = themed ? [themed.colours[0], themed.colours[2], ...themed.colours.slice(5)].map((colour): [string, string, string] => [...shadesOf(colour), `#${colour}`]) : [];
    return (
      <div className="colours">
        {tabs}
        {themed && (
          <div className="colour-own">
            <span>{themed.name.toUpperCase()}</span>
            {both(themeShades)}
          </div>
        )}
        <div className="colour-grid">
          {[0, 7, 14].map((from) => both(gradients.slice(from, from + 7).map(([light, dark, name]) => [light, dark, nameOf(name)])))}
        </div>
      </div>
    );
  }
  return (
    <div className="colours">
      {tabs}
      {!noneLast && noneLine}
      {theme === "slides" && themeRow}
      {theme !== "slides" && <>{rows.map((row, n) => (
        <div key={n} className="colour-row">
          {row.map((colour, at) => swatch(colour, nameOf(n * 10 + at)))}
        </div>
      ))}</>}
      {theme === "sheets" && themeRow}
      <div className="colour-own">
        <span>{t("colour.own")}</span>
        <div className="colour-row">
          {own.map((colour) => (
            swatch(colour, labelled(t("colour.own"), `#${colour}`))
          ))}
          <button type="button" className="colour-add" aria-label={t("colour.add")} title={t("colour.add")} onClick={() => picker.current?.click()}>+</button>
          {dropper && (
            <button type="button" className="colour-add" aria-label={t("colour.dropper")} title={t("colour.dropper")}
              onClick={() => void new dropper().open().then(({ sRGBHex }) => made(sRGBHex.replace("#", "").toUpperCase().slice(0, 6)), () => undefined)}>⌖</button>
          )}
          <input ref={picker} type="color" hidden onChange={(event) => made(event.target.value.slice(1).toUpperCase())} />
        </div>
      </div>
      {theme === "slides" && <div className="colour-grid">{rows.map((row, n) => (
        <div key={n} className="colour-row">
          {row.map((colour, at) => swatch(colour, nameOf(n * 10 + at)))}
        </div>
      ))}</div>}
      {noneLast && noneLine}
    </div>
  );
}
