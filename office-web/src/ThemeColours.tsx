// A presentation's Theme colours side sheet, as the original's theme builder
// opens it from its toolbar: the theme being edited, the theme colour chosen
// from its list, and the original's picker — a square of the hue's shades, a
// strip of hues, a dropper —, its hex and RGB boxes and its Basic palette to
// change it in. Each change is the theme's own (the engine's design.colors),
// so every slide and layout drawn in that colour follows.
import { useCallback, useEffect, useState } from "react";
import { CaretDownIcon, CaretRightIcon, CloseIcon } from "@leafen/shared-web/icons";
import { ColourPicker } from "./ColourPicker";
import { t, type MessageKey } from "./i18n";
import { Colours } from "./menus/Colours";
import "./sheet-panels.css";

type Engine = (command: string, params?: object) => Promise<unknown>;

/** The theme's colours as the original lists them, each by the slot of the file's colour scheme it is. */
const slots: [slot: string, label: MessageKey, n?: number][] = [
  ["dk1", "theme.textBackground", 1], ["lt1", "theme.textBackground", 2], ["dk2", "theme.textBackground", 3], ["lt2", "theme.textBackground", 4],
  ...[1, 2, 3, 4, 5, 6].map((n): [string, MessageKey, number] => [`accent${n}`, "theme.accent", n]),
  ["hlink", "theme.link"],
];
/** The engine's order of a scheme's colours (design.variants). */
const order = ["dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"];
const nameOf = ([, label, n]: (typeof slots)[number]) => t(label, { n: n ?? "" });

export function ThemeColours({ engine, ran, onRefused, onClose }: {
  engine: Engine;
  ran: () => void;
  /** Says why the engine wouldn't do what was pressed for. */
  onRefused: (error: unknown) => void;
  onClose: () => void;
}) {
  const [theme, setTheme] = useState("");
  const [colours, setColours] = useState<Record<string, string>>({});
  // None chosen at first, as the original's: it asks for one above.
  const [slot, setSlot] = useState<string | null>(null);
  const [listing, setListing] = useState(false);
  const [hex, setHex] = useState("");
  // The original's Basic palette, opened at first.
  const [basic, setBasic] = useState(true);
  const read = useCallback(async () => {
    const { current = 0, theme: name = "", variants = [] } = ((await engine("design.variants").catch(() => null)) ?? {}) as {
      current?: number; theme?: string; variants?: { colors?: string[] }[];
    };
    const now = variants[current]?.colors ?? [];
    setTheme(name);
    setColours(Object.fromEntries(order.map((one, at) => [one, (now[at] ?? "").replace("#", "").toUpperCase()])));
  }, [engine]);
  useEffect(() => void read(), [read]);
  useEffect(() => setHex(slot ? colours[slot] ?? "" : ""), [colours, slot]);
  const put = async (colour: string | null) => {
    if (!slot || !colour || !/^[0-9A-Fa-f]{6}$/u.test(colour)) return;
    setColours((before) => ({ ...before, [slot]: colour.toUpperCase() }));
    await engine("design.colors", { colors: { [slot]: `#${colour.toUpperCase()}` } }).catch(onRefused);
    ran();
    await read();
  };
  const chosen = slots.find(([one]) => one === slot);
  const rgb = slot && /^[0-9A-F]{6}$/u.test(colours[slot] ?? "") ? [0, 2, 4].map((at) => parseInt(colours[slot].slice(at, at + 2), 16)) : null;
  const channel = (at: number, value: string) => {
    if (!rgb) return;
    const next = [...rgb];
    next[at] = Math.max(0, Math.min(255, Number(value) || 0));
    void put(next.map((part) => part.toString(16).padStart(2, "0")).join(""));
  };
  const dot = (one: string) => <span className="theme-colour-swatch" style={{ background: colours[one] ? `#${colours[one]}` : undefined }} />;
  return (
    <aside className="comments sheet-panel theme-colours" aria-label={t("theme.colours")}>
      <div className="comments-head">
        <PaletteMark />
        <h2>{t("theme.colours")}</h2>
        <button className="round small" aria-label={t("theme.closeSheet")} title={t("theme.closeSheet")} onClick={onClose}><CloseIcon /></button>
      </div>
      <div><p className="stats-note">{t("theme.current")}</p><strong>{theme}</strong></div>
      <div className="theme-colour-pick">
        <button type="button" aria-haspopup="listbox" aria-expanded={listing} onClick={() => setListing(!listing)}>
          <small>{t(chosen ? "theme.colour" : "theme.choose")}</small>
          {chosen && <>{dot(chosen[0])}<span>{nameOf(chosen)}</span></>}
          <span className="theme-colour-caret" aria-hidden>{listing ? "▴" : "▾"}</span>
        </button>
        {listing && (
          <div role="listbox" aria-label={t("theme.choose")}>
            {slots.map((one) => (
              <button key={one[0]} type="button" role="option" aria-selected={one[0] === slot} onClick={() => (setSlot(one[0]), setListing(false))}>
                {dot(one[0])}<span>{nameOf(one)}</span>
              </button>
            ))}
          </div>
        )}
      </div>
      {!chosen ? <p className="stats-note">{t("theme.pickFirst")}</p> : (
        <>
          <section className="stats-card theme-colour-card">
            <ColourPicker hex={colours[chosen[0]] ?? ""} onPick={(colour) => void put(colour)} />
            <label className="theme-colour-field"><span>{t("theme.hex")}</span>
              <input value={`#${hex}`} maxLength={7} onChange={(event) => setHex(event.target.value.replace(/^#/u, ""))}
                onKeyDown={(event) => event.key === "Enter" && void put(hex)} onBlur={() => slot && hex !== colours[slot] && void put(hex)} />
            </label>
            <div className="theme-colour-rgb">
              {["R", "G", "B"].map((name, at) => (
                <label key={name} className="theme-colour-field"><span>{name}</span><input type="number" min={0} max={255} value={rgb?.[at] ?? ""} onChange={(event) => channel(at, event.target.value)} /></label>
              ))}
            </div>
          </section>
          <section className="theme-colour-basic">
            <button type="button" aria-expanded={basic} onClick={() => setBasic(!basic)}>
              {basic ? <CaretDownIcon size={18} /> : <CaretRightIcon size={18} />}{t("theme.basic")}
            </button>
            {basic && <Colours current={colours[chosen[0]]} onPick={(colour) => void put(colour)} />}
          </section>
        </>
      )}
    </aside>
  );
}

/** The original's palette mark before the sheet's name. */
const PaletteMark = () => (
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden>
    <path d="M12 4a8 8 0 1 0 0 16c1.5 0 2-1 1.5-2-.7-1.5.3-3 2-3H18a2 2 0 0 0 2-2c0-5-3.6-9-8-9zM8 12h.01M10 8h.01M14.5 8h.01" />
  </svg>
);
