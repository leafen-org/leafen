// ⌘K, Insert › Link and the toolbar's link, a box under what is linked: a field
// to search or paste a link in, with Apply; under it the drive's files most
// lately opened (or those whose names have what is typed), and the file's own
// places — a document's headings and bookmarks, a sheet's sheets, a
// presentation's slides — all of them behind "Headings and bookmarks". The link
// goes in by each engine's own command.
import { useEffect, useMemo, useRef, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { ArrowRightIcon, ArrowLeftIcon, BookmarkIcon, FileIcon, GlobeIcon, SearchIcon } from "@leafen/shared-web/icons";
import { fromStart } from "@leafen/shared-web/readingSides";
import { entered } from "../entered";
import { t, type MessageKey } from "../i18n";
import { whyNot } from "../protectedSheet";
import type { FileResource } from "../filesWire.generated";

type Control = { execute: (command: string, params?: object) => Promise<unknown>; uiInspect?: () => Promise<unknown> };
type Kind = "docx" | "xlsx" | "pptx";
/** A place the link may go to, and how its engine is told. */
type Target = { label: string; detail?: string; kind: "file" | "place" | "web"; link: Record<string, unknown> };

const looksLikeAddress = (text: string) => /^(https?:\/\/|mailto:|www\.)\S+$|^\S+\.[a-z]{2,}(\/\S*)?$/iu.test(text.trim());
const addressOf = (text: string) => (/^(https?:|mailto:)/iu.test(text.trim()) ? text.trim() : `https://${text.trim()}`);

/** The command that puts a link in, by kind: a document's, a sheet's cell's, a slide's. */
function linkIn(kind: Kind, control: Control, link: Record<string, unknown>, text: string | undefined) {
  if (kind === "xlsx") return control.execute("insert.link", { target: link.url ?? link.target, ...(text ? { text } : {}) });
  if (kind === "pptx") return control.execute("insert.hyperlink", { ...(link.url ? { url: link.url } : { slide: link.slide }), ...(text ? { text } : {}) });
  return control.execute("insert.link", { ...link, ...(text ? { text } : {}) });
}

/** The file's own places: headings and bookmarks, sheets, slides. */
async function placesOf(kind: Kind, control: Control): Promise<Target[]> {
  if (kind === "docx") {
    const { headings = [], bookmarks = [] } = (await control.execute("link.targets").catch(() => ({}))) as { headings?: { block: number; text: string }[]; bookmarks?: { name: string }[] };
    return [...headings.map((heading): Target => ({ label: heading.text, kind: "place", link: { heading: heading.block } })),
      ...bookmarks.map((bookmark): Target => ({ label: bookmark.name, kind: "place", link: { bookmark: bookmark.name } }))];
  }
  if (kind === "xlsx") {
    const { sheets = [] } = (await control.execute("document.inspect").catch(() => ({}))) as { sheets?: { name: string }[] };
    return sheets.map((sheet): Target => ({ label: sheet.name, kind: "place", link: { target: `'${sheet.name.replace(/'/gu, "''")}'!A1` } }));
  }
  const { slides = [] } = (await control.execute("document.inspect").catch(() => ({}))) as { slides?: { title?: string }[] };
  return slides.map((slide, at): Target => ({ label: slide.title || t("link.slide", { n: at + 1 }), kind: "place", link: { slide: at } }));
}

/** The drive's files, the lately opened first — but shortcuts and what the person took out of their views — or those named with what is typed. */
async function filesLike(text: string, signal: AbortSignal): Promise<Target[]> {
  const which = text ? `name contains '${text.replace(/['\\]/gu, "\\$&")}'` : "removedByMe = false and mimeType != 'application/vnd.google-apps.shortcut'";
  const query = new URLSearchParams({
    pageSize: "5", fields: "files(id,name,webViewLink)", orderBy: "viewedByMeTime desc",
    q: `trashed = false and mimeType != 'application/vnd.google-apps.folder' and ${which}`,
  });
  const answer = await fetchSignedIn(`/drive/v3/files?${query}`, { signal }).catch(() => null);
  if (!answer?.ok) return [];
  const { files = [] } = (await answer.json()) as { files?: Pick<FileResource, "id" | "name" | "webViewLink">[] };
  return files.map((file) => ({ label: shownFileName(file.name), kind: "file", link: { url: file.webViewLink ?? `${window.location.origin}/drive/file/d/${file.id}/view` } }));
}

export function LinkBox({ kind, control, selected, onClose }: { kind: Kind; control: Control; selected: string; onClose: () => void }) {
  const [text, setText] = useState("");
  /** The files found, and the words they were found for: what stands for other words is never linked by Enter. */
  const [files, setFiles] = useState<{ words: string; found: Target[] }>({ words: "", found: [] });
  /** The words Enter was pressed on before their files had come: the first of them is linked as they do. */
  const [waits, setWaits] = useState<string | null>(null);
  const [refused, setRefused] = useState<MessageKey | null>(null);
  const [places, setPlaces] = useState<Target[]>([]);
  const [allPlaces, setAllPlaces] = useState(false);
  const [where, setWhere] = useState({ insetInlineStart: Math.max(16, window.innerWidth / 2 - 162), top: 160 });
  const field = useRef<HTMLInputElement>(null);

  // Under the caret, where the engine says where it is; else under the toolbar's middle.
  useEffect(() => {
    void (async () => {
      const seen = (await control.uiInspect?.().catch(() => null)) as { caret?: { x: number; y: number; h: number }; canvasRect?: { x: number; y: number } } | null;
      const canvas = document.querySelector<HTMLCanvasElement>(".office-stage canvas")?.getBoundingClientRect();
      if (seen?.caret && canvas) {
        const insetInlineStart = Math.min(window.innerWidth - 340, Math.max(16, fromStart(canvas.left + seen.caret.x) - 24));
        const top = Math.min(window.innerHeight - 360, canvas.top + seen.caret.y + seen.caret.h + 6);
        setWhere({ insetInlineStart, top });
      }
    })();
    void placesOf(kind, control).then(setPlaces);
  }, [kind, control]);
  useEffect(() => {
    const words = looksLikeAddress(text) ? "" : text.trim();
    const asked = new AbortController();
    const later = window.setTimeout(() => void filesLike(words, asked.signal).then((found) => !asked.signal.aborted && setFiles({ words, found })), text ? 200 : 0);
    return () => {
      window.clearTimeout(later);
      asked.abort();
    };
  }, [text]);

  const apply = (target: Target) => {
    // Kept open where the engine wouldn't have it, a protected sheet's cell say: what was typed stays, with why.
    void linkIn(kind, control, target.link, selected ? undefined : target.label).then(onClose, (error) => setRefused(whyNot(error)));
  };
  const typed = text.trim();
  const came = files.words === typed;
  // Till the files of what is typed come, those here that its words are in too.
  const shownFiles = came || looksLikeAddress(typed) ? files.found : files.found.filter((file) => file.label.toLowerCase().includes(typed.toLowerCase()));
  const shownPlaces = useMemo(() => places.filter((place) => !typed || place.label.toLowerCase().includes(typed.toLowerCase())), [places, typed]);
  const web: Target | null = typed && looksLikeAddress(typed) ? { label: typed, kind: "web", link: { url: addressOf(typed), target: addressOf(typed) } } : null;
  const enter = () => {
    if (!typed) return;
    const first = web ?? (came ? files.found[0] ?? shownPlaces[0] : undefined);
    if (first) apply(first);
    else if (!came) setWaits(typed);
  };
  useEffect(() => {
    if (waits === null || !came) return;
    setWaits(null);
    if (waits === typed) enter();
    // Only as the files come.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [waits, came]);
  const mark = (target: Target) => (target.kind === "file" ? <FileIcon size={18} /> : target.kind === "web" ? <GlobeIcon size={18} /> : <BookmarkIcon size={18} />);
  const row = (target: Target, at: number) => (
    <button key={`${target.kind}${at}${target.label}`} type="button" role="option" className="link-row" onClick={() => apply(target)}>
      {mark(target)}<span>{target.label}</span>
    </button>
  );
  return (
    <>
      <div className="link-over" onPointerDown={onClose} />
      <div className="link-box" role="dialog" aria-label={t("link.title")} style={where}
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        {allPlaces ? (
          <>
            <div className="link-head">
              <button type="button" className="round small" aria-label={t("link.back")} title={t("link.back")} onClick={() => setAllPlaces(false)}><ArrowLeftIcon size={18} /></button>
              <span>{t(kind === "docx" ? "link.places" : kind === "xlsx" ? "link.sheets" : "link.slides")}</span>
            </div>
            <div className="link-rows" role="listbox">{places.length ? places.map(row) : <p className="muted">{t("link.noPlaces")}</p>}</div>
          </>
        ) : (
          <>
            <div className="link-field">
              <label>
                <SearchIcon size={18} />
                <input ref={field} autoFocus value={text} placeholder={t("link.search")} aria-label={t("link.search")} onChange={(event) => (setText(event.target.value), setWaits(null), setRefused(null))}
                  onKeyDown={(event) => entered(event) && enter()} />
              </label>
              <button type="button" className="link-apply" disabled={!web} onClick={() => web && apply(web)}>{t("link.apply")}</button>
            </div>
            <div className="link-rows" role="listbox">
              {web && row(web, 0)}
              {shownFiles.map(row)}
              {shownPlaces.slice(0, 3).map(row)}
            </div>
            <button type="button" className="link-more" onClick={() => setAllPlaces(true)}>
              <span>{t(kind === "docx" ? "link.places" : kind === "xlsx" ? "link.sheets" : "link.slides")}</span><ArrowRightIcon size={18} />
            </button>
          </>
        )}
        {refused && <p className="box-refused" role="alert">{t(refused)}</p>}
      </div>
    </>
  );
}
