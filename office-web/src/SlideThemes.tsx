// Slide › Change theme, a presentation's side sheet: the theme the presentation has, folded, then those offered, each by
// a card that shows a title slide's words in its colours and fonts; pressed, the presentation has it at once. Import
// theme takes the theme of another presentation, a template or a theme file, of the drive's or the computer's.
import { useCallback, useEffect, useRef, useState, type KeyboardEvent } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { CaretDownIcon, CaretRightIcon } from "@leafen/shared-web/icons";
import { base64Of } from "./base64";
import { t } from "./i18n";
import { ToolMark } from "./menus/icons";
import { deckTheme, sameTheme, themeBytes, themesOffered, themeTypes, type DeckTheme } from "./menus/slideTheme";
import { OpenFile } from "./OpenFile";
import { PanelHead } from "./PanelParts";
import { Said, saidOf } from "./refusals";
import "./sheet-panels.css";
import "./sheet-themes.css";
import "./motion-panel.css";

type Engine = (command: string, params?: object) => Promise<unknown>;

export function SlideThemes({ engine, seen, ran, onClose }: { engine: Engine; seen?: unknown; ran: () => void; onClose: () => void }) {
  const [now, setNow] = useState<DeckTheme | null>(null);
  const [offered, setOffered] = useState<DeckTheme[]>([]);
  const [unfolded, setUnfolded] = useState(false);
  const [importing, setImporting] = useState(false);
  const [failed, setFailed] = useState("");
  const doing = useRef(0);
  const read = useCallback(async () => {
    const asked = doing.current;
    const theme = await deckTheme(engine, unfolded);
    if (asked === doing.current) setNow(theme);
  }, [engine, unfolded]);
  const wrong = useCallback((error: unknown) => setFailed(saidOf(error)), []);
  useEffect(() => void read().catch(wrong), [read, seen, wrong]);
  useEffect(() => void themesOffered(engine).then(setOffered, wrong), [engine, wrong]);
  /** Does one thing to the theme, and reads what the presentation has then. */
  const put = (work: () => Promise<unknown>) => {
    doing.current += 1;
    setFailed("");
    void work().catch(wrong).then(() => (ran(), read())).catch(wrong);
  };
  const take = (name: string, file: () => Promise<Blob>) => {
    setImporting(false);
    put(async () => {
      const bytes = await themeBytes(new Uint8Array(await (await file()).arrayBuffer()));
      // The engine says no more than that it isn't one: a file it couldn't read is told of in the screen's words.
      return engine("design.browseTheme", { name, data: await base64Of(new Blob([bytes as BlobPart])) }).catch(() => Promise.reject(new Said(t("theme.notOne", { name }))));
    });
  };
  const card = (theme: DeckTheme, pressed: boolean, press: () => void) => (
    <button type="button" className="theme-card" aria-pressed={pressed} onClick={press}><Card theme={theme} /><bdi>{theme.name}</bdi></button>
  );
  return (
    <>
      <aside className="comments sheet-panel motion sheet-themes" aria-label={t("slides.themeWord")} onKeyDown={(event: KeyboardEvent) => event.key === "Escape" && !event.defaultPrevented && onClose()}>
        <PanelHead icon={<ToolMark name="theme" />} title={t("slides.themeWord")} onClose={onClose} />
        {failed && <p className="compare-failed" role="alert">{failed}</p>}
        <div className="motion-card">
          <button type="button" className="motion-head part-first" aria-expanded={unfolded} onClick={() => setUnfolded(!unfolded)}>
            {unfolded ? <CaretDownIcon size={16} /> : <CaretRightIcon size={16} />}<span>{t("theme.ofDeck")}</span>
          </button>
          {unfolded && now && <div className="motion-body"><div className="theme-card"><Card theme={now} /><bdi>{now.name}</bdi></div></div>}
        </div>
        <ul className="theme-cards">
          {offered.map((theme) => (
            <li key={theme.name}>{card(theme, now !== null && sameTheme(theme, now), () => (setNow(theme), put(() => engine("design.theme", { name: theme.name }))))}</li>
          ))}
        </ul>
        <div className="motion-foot"><button type="button" className="pill primary" onClick={() => setImporting(true)}>{t("slides.importTheme")}</button></div>
      </aside>
      {importing && (
        <OpenFile kind="presentation" types={themeTypes} title="slides.importTheme" language={document.documentElement.lang} onClose={() => setImporting(false)}
          onOpen={(file) => take(file.name, async () => {
            const answer = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(file.id)}?alt=media`);
            if (!answer.ok) throw new Error(`theme ${answer.status}`);
            return answer.blob();
          })}
          onUpload={([file]) => file && take(file.name, async () => file)} />
      )}
    </>
  );
}

/** A theme at work: a title and a subtitle in its fonts on its ground, and its six accents. */
function Card({ theme: { colours, major, minor } }: { theme: DeckTheme }) {
  const [text = "currentColor", ground = "none"] = colours;
  const family = (font: string) => ({ fontFamily: `"${font}", system-ui, sans-serif` });
  return (
    <svg className="theme-sample" viewBox="0 0 288 162" aria-hidden>
      <rect width="288" height="162" fill={ground} />
      <g fill={text} textAnchor="middle">
        <text x="144" y="78" fontSize="26" style={family(major)}>{t("theme.sampleTitle")}</text>
        <text x="144" y="100" fontSize="12" opacity=".75" style={family(minor)}>{t("theme.sampleSubtitle")}</text>
      </g>
      {colours.slice(4, 10).map((colour, at) => <rect key={at} x={96 + at * 16} y="126" width="16" height="6" fill={colour} />)}
    </svg>
  );
}
