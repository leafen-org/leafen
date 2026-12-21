// A theme of one's own, as Slack's 사용자 지정 테마 makes one: four colors —
// the sidebar's (시스템 탐색), the chosen row's (선택된 항목), the presence
// dot's (현재 상태) and the counts' (알림) — and whether the window's ground
// mixes in the chosen row's color (창 그라데이션) and, in the light mode,
// whether the sidebar stays dark (더 어두운 사이드바, on by default).
// Every other color of the theme is made from them as Slack's are: the same
// hue at the lightness Slack gives each part, in the OKLCH space (measured
// on Slack's screen for two themes of four colors each; its own rule isn't
// published, so these are its lightnesses, not its formula). Where Slack's
// words would stand light on a light color, they turn dark, so they read.
// Drawn on the root as its tokens, over the stylesheets' themes.

export type Custom = { colors: [string, string, string, string]; gradient: boolean; darker: boolean };

const HEX = /^#?([0-9a-f]{6})$/i;

/** A color as #RRGGBB in capitals, or null. */
export function hexOf(text: string): string | null {
  const found = HEX.exec(text.trim());
  return found ? `#${found[1]!.toUpperCase()}` : null;
}

/** Four colors as Slack's theme strings have them: four #RRGGBB, commas with or without spaces. */
export function parseColors(text: string): Custom["colors"] | null {
  const parts = text.split(",").map(hexOf);
  return parts.length >= 4 && parts.slice(0, 4).every(Boolean) ? (parts.slice(0, 4) as Custom["colors"]) : null;
}

/** As kept on the account: "#A,#B,#C,#D", and how it is kept in this browser with its two choices. */
export const colorsText = (colors: Custom["colors"]) => colors.join(",");
export const keptText = (custom: Custom) => `${colorsText(custom.colors)}|${custom.gradient ? "1" : "0"}${custom.darker ? "1" : "0"}`;
export function fromKept(text: string | null): Custom | null {
  const [colors, flags = "01"] = (text ?? "").split("|");
  const four = parseColors(colors ?? "");
  return four && { colors: four, gradient: flags[0] === "1", darker: flags[1] !== "0" };
}

type Lch = [number, number, number];
const toLinear = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
const toGamma = (v: number) => (v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055);

function lchOf(hex: string): Lch {
  const [r, g, b] = [1, 3, 5].map((at) => toLinear(parseInt(hex.slice(at, at + 2), 16) / 255)) as [number, number, number];
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const a = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const bb = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, Math.hypot(a, bb), Math.atan2(bb, a)];
}

/** An OKLCH color as #RRGGBB(AA), its chroma lessened till it fits the screen's colors. */
function hexFrom([lightness, chroma, hue]: Lch, alpha = 1): string {
  for (let c = chroma; ; c *= 0.9) {
    const a = c * Math.cos(hue);
    const b = c * Math.sin(hue);
    const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3;
    const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3;
    const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3;
    const rgb = [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s];
    if (c > 0.002 && rgb.some((v) => v < -0.001 || v > 1.001)) continue;
    const byte = (v: number) => Math.round(Math.min(1, Math.max(0, v)) * 255).toString(16).padStart(2, "0");
    return `#${rgb.map((v) => byte(toGamma(Math.min(1, Math.max(0, v))))).join("")}${alpha < 1 ? byte(alpha) : ""}`;
  }
}

/** A color by its bytes, as #RRGGBB(AA). */
const bytes = (rgb: number[], alpha = 1) => `#${[...rgb, ...(alpha < 1 ? [Math.round(alpha * 255)] : [])].map((v) => v.toString(16).padStart(2, "0")).join("")}`;

/** A color of the same hue at a lightness, its chroma at most `most`. */
const at = ([, chroma, hue]: Lch, lightness: number, most: number, alpha = 1) => hexFrom([lightness, Math.min(chroma, most), hue], alpha);
/** Light enough that dark words read on it. */
const isLight = ([lightness]: Lch) => lightness > 0.72;
/** A color as it is, given an alpha. */
const withAlpha = (hex: string, alpha: number) => hexFrom(lchOf(hex), alpha);

/** The theme's tokens in a mode, and whether its sidebar and its top bar are light grounds (themes.css). */
export function customTokens(custom: Custom, light: boolean): { tokens: Record<string, string>; side: boolean; top: boolean } {
  const [nav, chosen, , notice] = custom.colors.map(lchOf) as [Lch, Lch, Lch, Lch];
  const tint = (alpha: number) => at(nav, 0.97, 0.05, alpha);
  const pale = isLight(nav);
  // Slack's dark ground and its gradient's second color; a light mode's
  // sidebar left light lifts the ground to the color itself.
  const dark = !light || (custom.darker && !pale);
  const ground = dark ? at(nav, 0.3, 0.11) : at(nav, pale ? 0.92 : 0.37, 0.12);
  const second = custom.gradient ? at(chosen, dark ? 0.18 : 0.24, 0.09) : at(nav, dark ? 0.18 : 0.26, 0.08);
  const ink = at(nav, 0.16, 0.04);
  const words = dark ? at(nav, 0.92, 0.1, light ? 0.9 : 0.8) : withAlpha(ink, 0.8);
  const side = light && !dark;
  const tokens: Record<string, string> = {
    "--m-theme-deep": second,
    "--m-theme-glow": ground,
    "--m-swatch-a": light ? ground : second,
    "--m-swatch-b": light ? second : ground,
    // Slack's own: the dark mode's sidebar a veil of near black, a light one white.
    "--m-sidebar": !light ? bytes([16, 18, 20], 0.6) : dark ? tint(0.11) : bytes([255, 255, 255], 0.9),
    "--m-sidebar-text": words,
    "--m-sidebar-selected": custom.colors[1],
    "--m-sidebar-picked": isLight(chosen) ? at(chosen, 0.2, 0.04) : at(chosen, 0.975, 0.02),
    "--m-sidebar-hover": side ? at(nav, 0.45, 0.12, 0.06) : tint(0.08),
    "--m-rail-icon": tint(0.25),
    "--m-rail-badge": custom.colors[3],
    "--m-rail-badge-text": isLight(notice) ? at(notice, 0.2, 0.04) : at(notice, 0.976, 0.014),
    "--m-search": tint(0.25),
    "--m-search-over": light ? at(nav, 0.5, 0.12, 0.08) : tint(0.08),
    "--m-accent-page": light && !pale ? custom.colors[0] : at(nav, 0.92, 0.1),
    "--m-accent-ground": at(nav, 0.92, 0.1),
    "--m-avatar": pale ? at(nav, 0.45, 0.12) : custom.colors[0],
    "--m-setup-line": side ? at(nav, 0.45, 0.12, 0.13) : tint(0.22),
    "--m-setup-done-text": dark ? at(nav, 0.92, 0.1, 0.6) : withAlpha(ink, 0.6),
    "--m-present": custom.colors[2],
    "--m-ink": ink,
    "--m-ink-soft": withAlpha(ink, 0.8),
    "--m-ink-line": withAlpha(ink, 0.13),
  };
  // A light ground everywhere: the top bar's words in the ink too (themes.css).
  return { tokens, side, top: light && pale && !dark };
}

/** Four colors chosen at random, as Slack's 깜짝 제안: a sidebar's, a chosen row's of another hue, a green and a red-ish count. */
export function suggestion(): Custom["colors"] {
  const hue = Math.random() * Math.PI * 2;
  const other = hue + Math.PI * (0.5 + Math.random());
  return [
    hexFrom([0.3 + Math.random() * 0.25, 0.09, hue]).toUpperCase(),
    hexFrom([0.45 + Math.random() * 0.2, 0.13, other]).toUpperCase(),
    hexFrom([0.72, 0.15, 2.6]).toUpperCase(),
    hexFrom([0.6 + Math.random() * 0.2, 0.14, hue + Math.PI]).toUpperCase(),
  ];
}
