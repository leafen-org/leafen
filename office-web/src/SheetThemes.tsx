// Format › Theme, a spreadsheet's side sheet: the theme it has now, and those offered, each by a card that shows a
// number, a chart, a table and a pie in its colours; pressed, the workbook has it. Customize opens the theme's own
// font and colours, each put in the workbook as it is picked — where the engine tells what they are now —: what was
// given one of the theme's colours, or its font, follows.
import { useCallback, useEffect, useRef, useState, type KeyboardEvent } from "react";
import { formatNumber, t } from "./i18n";
import { fontsOffered } from "./menus/common";
import { ToolMark } from "./menus/icons";
import { bookTheme, OWN, ownTheme, parts, putTheme, showTheme, themes, type BookTheme } from "./menus/sheetTheme";
import { Choice, ColourField, PanelHead } from "./PanelParts";
import { saidOf } from "./refusals";
import "./sheet-panels.css";
import "./sheet-themes.css";

type Engine = (command: string, params?: object) => Promise<unknown>;

export function SheetThemes({ engine, seen, ran, onClose }: { engine: Engine; seen?: unknown; ran: () => void; onClose: () => void }) {
  const [now, setNow] = useState<BookTheme | null>(null);
  const [own, setOwn] = useState(false);
  const [failed, setFailed] = useState("");
  const doing = useRef(0);
  const read = useCallback(async () => {
    const asked = doing.current;
    const theme = await bookTheme(engine);
    if (asked === doing.current) setNow(theme), showTheme(theme);
  }, [engine]);
  useEffect(() => void read().catch((error: unknown) => setFailed(saidOf(error))), [read, seen]);
  const put = (theme: BookTheme) => {
    doing.current += 1;
    setNow(theme);
    setFailed("");
    putTheme(engine, theme).then(ran, (error: unknown) => (setFailed(saidOf(error)), read())).catch(() => undefined);
  };
  const known = now && themes.find(({ name, colours }) => name === now.name && colours.every((colour, at) => colour === now.colours[at]));
  // The file's own theme stays among those offered once another is chosen.
  const mine = now && !known ? now : ownTheme();
  const nameOf = known ? known.name : t("theme.own");
  const swap = (at: number, colour: string) => now && put({ ...now, name: OWN, colours: now.colours.map((one, place) => (place === at ? colour : one)) });
  const fonts = now?.body && !fontsOffered().includes(now.body) ? [now.body, ...fontsOffered()] : fontsOffered();
  return (
    <aside className="comments sheet-panel sheet-themes" aria-label={t("format.theme")} onKeyDown={(event: KeyboardEvent) => event.key === "Escape" && !event.defaultPrevented && onClose()}>
      <PanelHead icon={<ToolMark name="theme" />} title={t("format.theme")} onClose={onClose} />
      {now && (
        <div className="theme-now">
          <span><small>{t("theme.current")}</small><strong>{nameOf}</strong></span>
          {now.told && <button type="button" className="pill primary" onClick={() => setOwn(!own)}>{t(own ? "rule.done" : "theme.customize")}</button>}
        </div>
      )}
      {failed && <p className="compare-failed" role="alert">{failed}</p>}
      {now && own && (
        <>
          <Card colours={now.colours} font={now.body} />
          <Choice label={t("tool.font")} value={now.body} choices={fonts.map((name): [string, string] => [name, name])} onChoose={(font) => put({ ...now, name: OWN, heading: font, body: font })} />
          <div className="theme-parts" role="group" aria-label={t("theme.ownColours")}>
            {parts.map(([at, label, n]) => {
              const said = t(label, { n: n ?? "" });
              return <div key={at} className="part-field part-row"><span>{said}</span><ColourField label={said} colour={now.colours[at]} onPick={(colour) => colour && swap(at, colour)} /></div>;
            })}
          </div>
        </>
      )}
      {now && !own && (
        <ul className="theme-cards">
          {mine && (
            <li>
              <button type="button" className="theme-card" aria-pressed={!known} onClick={() => known && put({ ...now, name: mine.name, colours: mine.colours })}>
                <Card colours={mine.colours} font={now.body} /><span>{t("theme.own")}</span>
              </button>
            </li>
          )}
          {themes.map((theme) => (
            <li key={theme.name}>
              <button type="button" className="theme-card" aria-pressed={theme === known} onClick={() => put({ ...now, name: theme.name, colours: theme.colours })}>
                <Card colours={theme.colours} font={now.body} /><bdi>{theme.name}</bdi>
              </button>
            </li>
          ))}
        </ul>
      )}
    </aside>
  );
}

const sample = 208;
/** A theme's colours at work: a number under its name, columns, a table's rows and a pie. */
function Card({ colours, font }: { colours: string[]; font: string }) {
  const [light, dark, soft] = colours.map((colour) => `#${colour}`);
  const accents = colours.slice(4, 10).map((colour) => `#${colour}`);
  const slices = [0.36, 0.26, 0.17, 0.09, 0.07, 0.05];
  let from = 0;
  const pie = slices.map((part, at) => {
    const [start, end] = [from, (from += part)].map((turn) => [178 + 23 * Math.sin(turn * 2 * Math.PI), 108 - 23 * Math.cos(turn * 2 * Math.PI)]);
    return <path key={at} d={`M178 108 L${start.join(" ")} A23 23 0 ${part > 0.5 ? 1 : 0} 1 ${end.join(" ")}Z`} fill={accents[at]} />;
  });
  return (
    <svg className="theme-sample" viewBox="0 0 252 156" aria-hidden>
      <rect width="252" height="156" fill={light} />
      <g fill={dark} style={{ fontFamily: `"${font}", system-ui, sans-serif` }}>
        <text x="24" y="28" fontSize="8.5">{t("theme.sample")}</text>
        <text x="24" y="58" fontSize="24" fontWeight="600">{formatNumber(sample)}</text>
        <path d="M24 33h98v.8H24z" />
      </g>
      {[0, 1, 2].map((at) => <g key={at}><rect x={146 + at * 26} y="42" width="10" height="26" fill={accents[0]} /><rect x={156 + at * 26} y="34" width="10" height="34" fill={accents[1]} /></g>)}
      <path d="M142 68.5h82" stroke={dark} strokeWidth=".6" opacity=".5" />
      <rect x="24" y="82" width="98" height="8" fill={accents[0]} />
      {[0, 1, 2, 3, 4].map((at) => <rect key={at} x="24" y={90 + at * 8} width="98" height="8" fill={at % 2 ? soft : light} />)}
      <path d="M24 130.5h98" stroke={dark} strokeWidth=".8" />
      {pie}
    </svg>
  );
}
