// What stands beside a film: its transcript, read from its captions, to look
// through and go along the film by, and the chapters it was saved with. Both
// are the film's own words: Leafen makes neither by itself.
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import type { DriveFile } from "../api";
import { useFilmAt, useFilmRead, type FilmRead } from "../captions/tracks";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import type { MenuItem } from "../Menu";
import { minutes, playFrom } from "./MediaView";
import { passagesOf, type Passage } from "./passages";
import "./filmSide.css";

export type FilmPart = "transcript" | "chapters";
export const isFilmPart = (part: string | null): part is FilmPart => part === "transcript" || part === "chapters";

/**
 * A film's transcript and chapters as the preview offers them: its two buttons, their lines in a menu, and the pane
 * open. A film with no captions has its transcript's button dimmed; one with no chapters has none for them.
 */
export function useFilmSide({ file, on, part, onPart, say, link }: {
  file: DriveFile | null; on: boolean; part: string | null; onPart: (part: FilmPart | null) => void;
  /** Tells what was done; the address that opens the film. */ say: (text: string) => void; link: () => string;
}): { tools: ReactNode; items: MenuItem[]; pane: ReactNode; chapters: (() => void) | undefined } {
  const read = useFilmRead(on && file ? file.id : null, file?.headRevisionId);
  if (!on || !file) return { tools: null, items: [], pane: null, chapters: undefined };
  const one = (name: FilmPart, icon: IconName, there: boolean) => ({ name, icon, there, label: t(`film.${name}`), press: () => onPart(part === name ? null : name) });
  const parts = [...(read.chapters.length ? [one("chapters", "list", true)] : []), one("transcript", "text", read.tracks.length > 0)];
  return {
    tools: parts.map(({ name, icon, there, label, press }) => (
      <button key={name} className="pv-film-tool" aria-pressed={part === name} disabled={!there} data-tip={there ? undefined : t("film.noCaptions")} onClick={press}>
        <Icon name={icon} size={20} /> {label}
      </button>
    )),
    items: parts.map(({ name, icon, there, label, press }) => ({ label, icon, disabled: !there, checked: part === name || undefined, onSelect: press })),
    pane: isFilmPart(part) && parts.some(({ name, there }) => name === part && there)
      ? <FilmSide key={`${file.id} ${part}`} part={part} read={read} say={say} link={link} onClose={() => onPart(null)} /> : null,
    chapters: read.chapters.length ? () => onPart(part === "chapters" ? null : "chapters") : undefined,
  };
}

function FilmSide({ part, read, say, link, onClose }: { part: FilmPart; read: FilmRead; say: (text: string) => void; link: () => string; onClose: () => void }) {
  const text = read.tracks[0]?.text ?? "";
  const passages = useMemo(
    () => (part === "chapters" ? read.chapters.map(({ at, title }) => ({ at, text: title })) : passagesOf(text)), [part, text, read.chapters]);
  const times = useMemo(() => passages.map(({ at }) => at), [passages]);
  const now = useFilmAt(times);
  const [sought, setSought] = useState("");
  const wanted = sought.trim().toLocaleLowerCase();
  const found = wanted ? passages.filter((passage) => passage.text.toLocaleLowerCase().includes(wanted)) : passages;
  const list = useRef<HTMLDivElement>(null);
  // The passage being said stays in the middle of the pane, but while the pointer or the keyboard is in it.
  useEffect(() => {
    const pane = list.current;
    const row = pane?.querySelector<HTMLElement>("[aria-current]");
    if (!pane || !row || pane.matches(":hover") || pane.contains(document.activeElement)) return;
    pane.scrollTo({ top: row.offsetTop - (pane.clientHeight - row.offsetHeight) / 2, behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  }, [now, wanted]);
  const copy = async ({ at }: Passage) => {
    const address = new URL(link());
    address.searchParams.set("usp", "sharing");
    address.searchParams.set("t", String(Math.floor(at)));
    if (await copyText(address.href)) say(t("film.linkCopied", { time: minutes(at) }));
  };
  return (
    <aside className="film-side" aria-label={t(`film.${part}`)}>
      <div className="film-side-head">
        <h2>{t(`film.${part}`)}</h2>
        <button className="icon-button on-dark" aria-label={t("details.close")} onClick={onClose}><Icon name="close" size={24} /></button>
      </div>
      <div className="film-side-list" ref={list}>
        {part === "transcript" && (
          <div className="film-search">
            <label>
              <Icon name="search" size={24} />
              <input type="search" value={sought} placeholder={t("film.search")} aria-label={t("film.search")} onChange={(event) => setSought(event.target.value)}
                onKeyDown={(event) => event.key === "Escape" && !event.nativeEvent.isComposing && (event.stopPropagation(), sought ? setSought("") : onClose())} />
            </label>
          </div>
        )}
        {wanted && !found.length && <p className="film-none" role="status">{t("film.notFound")}</p>}
        {found.map((passage, index) => (
          <div key={index} className="film-passage" aria-current={!wanted && index === now ? true : undefined}>
            <button className="film-go" aria-label={t("film.from", { time: minutes(passage.at), text: passage.text })} onClick={() => playFrom(passage.at)}>
              <b>{minutes(passage.at)}</b> <span dir="auto">{passage.text}</span>
            </button>
            <button className="icon-button on-dark film-link" aria-label={t("film.copyLink")} data-tip={t("film.copyLink")} onClick={() => void copy(passage)}>
              <Icon name="link" size={24} />
            </button>
          </div>
        ))}
      </div>
    </aside>
  );
}

/** The time a link opens its film at, in seconds; 0 for one that says none. */
export function askedTime(): number {
  const said = Number(new URLSearchParams(window.location.search).get("t"));
  return Number.isFinite(said) && said > 0 ? said : 0;
}
