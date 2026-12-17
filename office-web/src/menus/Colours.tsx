// The palette a colour is picked in, laid out as the original's: a row of
// greys, one of plain colours, and each of those lighter and darker under it.
import { useRef, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { fileTheme } from "./fileTheme";
import type { Gradient } from "./types";

/** The original's palette, colour for colour: a row of greys, one of plain colours, three lighter and three darker. */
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
 * The original's gradients under its Gradient tab, light to dark, each drawn
 * along (linear, top to foot) and from the middle (radial): greys, light
 * colours and dark ones, seven of each, with the name of its colour.
 */
const gradients: [string, string, number][] = [
  ["4D4D4D", "000000", 0], ["696969", "1D1D1D", 21], ["8C8C8C", "404040", 22], ["BFBFBF", "737373", 23], ["DDDDDD", "919191", 24], ["F2F2F2", "A6A6A6", 5], ["FFFFFF", "B3B3B3", 9],
  ["F5D0D0", "D96868", 41], ["FDECDB", "F0AA63", 42], ["FFF6DB", "FAD15C", 43], ["DCECD5", "92BC81", 44], ["DFEAFB", "6E9CE7", 46], ["D4E5F5", "70A4D5", 47], ["DBD4EB", "9080BB", 48],
  ["DB0000", "540303", 61], ["F48108", "703D08", 62], ["FFC102", "795C04", 63], ["51AB2A", "203E13", 64], ["3176EE", "113D8A", 66], ["1076D2", "093053", 67], ["4D29AA", "1E123D", 68],
];

/** A theme colour's gradient as the original draws one: lighter at the top, darker at the foot. */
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

/** Each colour's name, as the original says it, by the screen's language. */
const named: Record<string, string[]> = {
  ko: [
    "검은색", "진한 회색 4", "진한 회색 3", "진한 회색 2", "진한 회색 1", "회색", "연한 회색 1", "연한 회색 2", "연한 회색 3", "흰색",
    "붉은 딸기색", "빨간색", "주황색", "노란색", "녹색", "녹청색", "밝은 파란색", "파란색", "보라색", "자홍색",
    "연한 붉은 딸기색 3", "연한 빨간색 3", "연한 주황색 3", "연한 노란색 3", "연한 녹색 3", "연한 녹청색 3", "연한 밝은 파란색 3", "하늘색 3", "연한 보라색 3", "연한 자홍색 3",
    "연한 붉은 딸기색 2", "연한 빨간색 2", "연한 주황색 2", "연한 노란색 2", "연한 녹색 2", "연한 녹청색 2", "연한 밝은 파란색 2", "하늘색 2", "연한 보라색 2", "연한 자홍색 2",
    "연한 붉은 딸기색 1", "연한 빨간색 1", "연한 주황색 1", "연한 노란색 1", "연한 녹색 1", "연한 녹청색 1", "연한 밝은 파란색 1", "하늘색 1", "연한 보라색 1", "연한 자홍색 1",
    "진한 붉은 딸기색 1", "진한 빨간색 1", "진한 주황색 1", "진한 노란색 1", "진한 녹색 1", "진한 녹청색 1", "진한 밝은 파란색 1", "진한 파란색 1", "진한 보라색 1", "진한 자홍색 1",
    "진한 붉은 딸기색 2", "진한 빨간색 2", "진한 주황색 2", "진한 노란색 2", "진한 녹색 2", "진한 녹청색 2", "진한 밝은 파란색 2", "진한 파란색 2", "진한 보라색 2", "진한 자홍색 2",
    "진한 붉은 딸기색 3", "진한 빨간색 3", "진한 주황색 3", "진한 노란색 3", "진한 녹색 3", "진한 녹청색 3", "진한 밝은 파란색 3", "진한 파란색 3", "진한 보라색 3", "진한 자홍색 3",
  ],
  en: [
    "black", "dark gray 4", "dark gray 3", "dark gray 2", "dark gray 1", "gray", "light gray 1", "light gray 2", "light gray 3", "white",
    "red berry", "red", "orange", "yellow", "green", "cyan", "cornflower blue", "blue", "purple", "magenta",
    "light red berry 3", "light red 3", "light orange 3", "light yellow 3", "light green 3", "light cyan 3", "light cornflower blue 3", "light blue 3", "light purple 3", "light magenta 3",
    "light red berry 2", "light red 2", "light orange 2", "light yellow 2", "light green 2", "light cyan 2", "light cornflower blue 2", "light blue 2", "light purple 2", "light magenta 2",
    "light red berry 1", "light red 1", "light orange 1", "light yellow 1", "light green 1", "light cyan 1", "light cornflower blue 1", "light blue 1", "light purple 1", "light magenta 1",
    "dark red berry 1", "dark red 1", "dark orange 1", "dark yellow 1", "dark green 1", "dark cyan 1", "dark cornflower blue 1", "dark blue 1", "dark purple 1", "dark magenta 1",
    "dark red berry 2", "dark red 2", "dark orange 2", "dark yellow 2", "dark green 2", "dark cyan 2", "dark cornflower blue 2", "dark blue 2", "dark purple 2", "dark magenta 2",
    "dark red berry 3", "dark red 3", "dark orange 3", "dark yellow 3", "dark green 3", "dark cyan 3", "dark cornflower blue 3", "dark blue 3", "dark purple 3", "dark magenta 3",
  ],
};
const nameOf = (at: number) => (named[document.documentElement.lang.slice(0, 2)] ?? named.en)[at];

const keptOwn = "leafen:office:customColours";
/** The colours the person made their own, newest first, as the original's Custom row keeps them. */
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
  // The current colour is checked in the palette's own colours, not again in the theme's, as the original does.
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
    // Seven of a kind in a row, drawn along and then from the middle, as the original lays them.
    const both = (shades: [string, string, string][]) => (["linear", "radial"] as const).map((kind) => (
      <div key={kind} className="colour-row">
        {shades.map(([light, dark, name], at) => {
          const label = `${name} ${t(kind === "linear" ? "colour.linear" : "colour.radial")}`;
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
            swatch(colour, `${t("colour.own")}: #${colour}`)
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
