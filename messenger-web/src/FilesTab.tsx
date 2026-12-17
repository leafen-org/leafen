// The Files tab of the rail, as Slack's: in the sidebar's place its list
// ("파일" — 모든 파일), beside it "모든 파일": a search field, pills (전체 ·
// 내가 만든 항목 · 나와 공유한 항목), the kinds shown (Slack's seven on by
// default — of which the messenger has spreadsheets, presentations and PDFs —
// audio, video, images, snippets and email off) and the order, then a line
// per file (its mark, name, who and when; download and ⋮); the canvases and
// the lists alone, and the lists' items assigned to the reader; under them
// those opened last, the one open beside marked.
import { useState } from "react";

import { acted } from "./act";
import { AssignedItems } from "./AssignedItems";
import { EmojiWords } from "./EmojiFace";
import { openFile } from "./fileOpening";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { setListed } from "./myPrefs";
import { NewList } from "./NewList";
import { ReadEnd } from "./ReadEnd";
import { readFiles, useSoon, type Filed } from "./readFiles";
import { kindWords, markOf } from "./useAttachments";
import { useFresh } from "./useFresh";
import { useRead } from "./useRead";
import { useRecentGiven } from "./useRecentGiven";
import { useStarredFiles } from "./useStarredFiles";
import type { Words } from "./words";

// The kinds, Slack's on by default first.
const KINDS = [
  ["list", "kindLists", true],
  ["canvas", "kindCanvases", true],
  ["spreadsheets", "kindSpreadsheets", true],
  ["presentations", "kindPresentations", true],
  ["pdfs", "kindPdfs", true],
  ["audio", "kindAudio", false],
  ["videos", "kindVideos", false],
  ["images", "kindImages", false],
  ["emails", "kindEmails", false],
] as const;

// A canvas and a list among the files.
const GIVEN: Record<string, "canvas" | "list"> = { "application/vnd.slack-docs": "canvas", "application/vnd.slack-list": "list" };
const PLACES = [
  ["all", "allFiles", I.Files],
  ["canvas", "canvases", I.Canvas],
  ["list", "lists", I.ListTable],
  ["assigned", "assignedToMe", I.Checklist],
] as const;

export function useFilesTab(o: { t: Words; language: string; me: string; names: Record<string, string>; open: string; clearPage: () => void }) {
  const { t } = o;
  const [on, setOn] = useState(false);
  const recent = useRecentGiven(on, o.open);
  const starred = useStarredFiles(on);
  const [pill, setPill] = useState<"all" | "mine" | "shared">("all");
  const [kinds, setKinds] = useState<Set<string>>(() => new Set(KINDS.filter(([, , shown]) => shown).map(([kind]) => kind)));
  const [kindMenu, setKindMenu] = useState(false);
  // The rail's list: every file, the canvases or the lists alone, or what is
  // assigned to the reader.
  const [place, setPlace] = useState<(typeof PLACES)[number][0]>("all");
  const create = async () => {
    const answer = await acted("canvases.create");
    if (answer.ok) broadcast({ type: "open_canvas", file: String(answer.canvas_id) });
  };
  const [newest, setNewest] = useState(true);
  const [find, setFind] = useState("");
  const asked = useSoon(find.trim());
  const read = useRead<Filed>(on && place !== "assigned" && (place !== "all" || kinds.size > 0) ? `${place === "all" ? [...kinds].join(",") : place}|${pill}|${newest}|${asked}` : "", (cursor) =>
    readFiles({ types: place === "all" ? [...kinds].join(",") : place, query: asked, sort_dir: newest ? "" : "asc", ...(pill === "mine" ? { user: o.me } : {}) }, cursor),
  );
  useLive((event) => {
    if (on && (event.type === "file_deleted" || event.type === "file_change" || (event.type === "message" && event.files))) read.reload();
  });
  const shown = (useFresh(read.items) as Filed[]).filter((file) => pill !== "shared" || file.user !== o.me);
  const when = (at: number) => new Intl.DateTimeFormat(o.language, { month: "long", day: "numeric" }).format(new Date(at * 1000));
  const list = on ? (
    <div className="m-dms">
      <div className="m-dms-head">
        <h1>{t("files")}</h1>
      </div>
      <div className="m-files-nav" role="list">
        {PLACES.map(([key, word, Icon]) => (
          <button key={key} type="button" role="listitem" data-leads aria-current={!o.open && place === key} onClick={() => (o.clearPage(), setPlace(key))}><Icon size={16} />{t(word)}</button>
        ))}
        {recent.shown.length > 0 && <h2><I.Clock size={16} />{t("recentlyOpened")}</h2>}
        {recent.shown.map((one) => (
          <div key={one.id} role="listitem" className="m-files-recent" aria-current={o.open === one.id}>
            <button type="button" data-leads onClick={() => broadcast({ type: `open_${one.kind}`, file: one.id })}>
              {one.kind === "list" ? <I.ListTable size={16} /> : <I.Canvas size={16} />}
              <span><EmojiWords text={one.title || t("untitled")} /></span>
            </button>
            <button type="button" className="m-icon-button" aria-label={t("removeRecent")} title={t("removeRecent")} onClick={() => (recent.remove(one.id), o.open === one.id && o.clearPage())}><I.Close size={14} /></button>
          </div>
        ))}
        {/* Slack's "Starred": the files the reader starred (☆), or how to. */}
        <h2><I.Star size={16} />{t("filesStarred")}</h2>
        {starred.length === 0 && <p className="m-files-starred-help">{t("filesStarredHelp")}</p>}
        {starred.map((one) => (
          <div key={one.id} role="listitem" className="m-files-recent" aria-current={o.open === one.id}>
            <button type="button" data-leads disabled={one.kind === "file"} onClick={() => one.kind !== "file" && broadcast({ type: `open_${one.kind}`, file: one.id })}>
              {one.kind === "list" ? <I.ListTable size={16} /> : one.kind === "canvas" ? <I.Canvas size={16} /> : <I.Files size={16} />}
              <span><EmojiWords text={one.title || t("untitled")} /></span>
            </button>
            <button type="button" className="m-icon-button" aria-label={t("unstarFile")} title={t("unstarFile")} onClick={() => void setListed("starred_files", one.id, false)}><I.Close size={14} /></button>
          </div>
        ))}
      </div>
    </div>
  ) : undefined;
  const page = on ? (
    <div className="m-page m-all-files">
      <div className="m-page-head">
        <h1>{t(PLACES.find(([key]) => key === place)![1])}</h1>
        {place !== "list" && place !== "assigned" && <button type="button" className="m-green" onClick={() => void create()}><I.Plus size={14} /> {t("newCanvas")}</button>}
        {place !== "canvas" && <NewList t={t} names={o.names} />}
      </div>
      {place === "assigned" ? <AssignedItems t={t} language={o.language} me={o.me} /> : (<>
      <label className="m-dms-find m-files-find">
        <I.Search size={14} />
        <input value={find} placeholder={t("searchFiles")} onChange={(event) => setFind(event.target.value)} />
      </label>
      <div className="m-files-bar">
        {(["all", "mine", "shared"] as const).map((one) => (
          <button key={one} type="button" className="m-activity-chip" aria-pressed={pill === one} onClick={() => setPill(one)}>
            {t(one === "all" ? "all" : one === "mine" ? "createdByMe" : "sharedWithMe")}
          </button>
        ))}
        {place === "all" && <span className="m-activity-filterholder">
          <button type="button" className="m-activity-chip" aria-expanded={kindMenu} onClick={() => setKindMenu(!kindMenu)}>
            {t("kindsShown", { count: kinds.size })} <I.Caret size={10} />
          </button>
          {kindMenu && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setKindMenu(false)} />
              <div className="m-menu m-activity-filter" role="menu">
                {KINDS.map(([kind, word]) => (
                  <label key={kind} className="m-activity-filter-kind">
                    <input
                      type="checkbox"
                      checked={kinds.has(kind)}
                      onChange={() => setKinds((now) => {
                        const next = new Set(now);
                        if (next.has(kind)) next.delete(kind);
                        else next.add(kind);
                        return next;
                      })}
                    />
                    <span>{t(word)}</span>
                  </label>
                ))}
              </div>
            </>
          )}
        </span>}
        <span className="m-viewer-gap" />
        <select className="m-files-order" value={newest ? "newest" : "oldest"} onChange={(event) => setNewest(event.target.value === "newest")}>
          <option value="newest">{t("newestFirst")}</option>
          <option value="oldest">{t("oldestFirst")}</option>
        </select>
      </div>
      {shown.map((file) => GIVEN[file.mimetype] ? (
        <button key={file.id} type="button" className="m-files-line" onClick={() => broadcast({ type: `open_${GIVEN[file.mimetype]}`, file: file.id })}>
          <span className="m-file-mark">{GIVEN[file.mimetype] === "list" ? <I.ListTable size={18} /> : <I.Canvas size={18} />}</span>
          <span className="m-attached-words">
            <strong><EmojiWords text={file.title || t("untitled")} /></strong>
            <small>{(o.names[file.user] ?? file.user) + (file.user === o.me ? ` (${t("you")})` : "")} · {when(file.created)} · {t(GIVEN[file.mimetype] === "list" ? "listWord" : "canvas")}</small>
          </span>
        </button>
      ) : (
        <div key={file.id} className="m-files-line m-file-opens"
          onClick={(event) => !(event.target as HTMLElement).closest("a") && openFile(file, o.names[file.user] ?? file.user, new Date(file.created * 1000))}>
          <span className="m-file-mark">{markOf(file.name)}</span>
          <span className="m-attached-words">
            <strong><EmojiWords text={file.title} /></strong>
            <small>{(o.names[file.user] ?? file.user) + (file.user === o.me ? ` (${t("you")})` : "")} · {when(file.created)} · {kindWords(t, file.name, file.mimetype)}</small>
          </span>
          <span className="m-viewer-gap" />
          <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
          <a className="m-icon-button" href={file.url} target="_blank" rel="noreferrer" aria-label={t("viewRawFile")} title={t("viewRawFile")}><I.Kebab size={16} /></a>
        </div>
      ))}
      <ReadEnd t={t} read={read} />
      {shown.length === 0 && (kinds.size === 0 || (read.known && !read.left && !read.why)) && <p className="m-empty">{t(place === "list" ? "noLists" : place === "canvas" ? "noCanvases" : "noFilesShown")}</p>}
      </>)}
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), list, page };
}
