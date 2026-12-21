// The Files tab of the rail, as Slack's: in the sidebar's place its list
// ("파일" — 모든 파일), beside it "모든 파일": a search field, pills (전체 ·
// 내가 만든 항목 · 나와 공유한 항목), the kinds shown (Slack's seven on by
// default — of which the messenger has spreadsheets, presentations and PDFs —
// audio, video, images, snippets and email off; 모두 선택 · 모두 지우기 · 필터
// 재설정) and the order (최근에 확인함 · 마지막으로 업데이트함), then a line
// per file (its mark, name, who and when they last opened it or it changed;
// download and ⋮); the canvases and the lists alone, the lists' items
// assigned to the reader, and 삭제됨 (DeletedFiles.tsx); under them those
// opened last, the one open beside marked.
import { useState } from "react";

import { acted } from "./act";
import { AssignedItems } from "./AssignedItems";
import { agoWords, DeletedFiles } from "./DeletedFiles";
import { EmojiWords } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import { openFile } from "./fileOpening";
import { FileSectionRows, useFileSections } from "./FileSections";
import { useFileTools } from "./FileTools";
import { useFrontline } from "./guest";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { setListed } from "./myPrefs";
import { NewList } from "./NewList";
import { narrow } from "./phone";
import { ReadEnd } from "./ReadEnd";
import { readFiles, useSoon, type Filed } from "./readFiles";
import { GIVEN_KINDS as GIVEN, kindOf, markOf } from "./fileKinds";
import { useFresh } from "./useFresh";
import { useRead } from "./useRead";
import { useRecentGiven } from "./useRecentGiven";
import { Under } from "./Under";
import { useStarredFiles, type StarredFile } from "./useStarredFiles";
import type { Word, Words } from "./words";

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
  ["snippets", "kindSnippets", false],
  ["emails", "kindEmails", false],
] as const;
const SHOWN_FIRST = () => new Set<string>(KINDS.filter(([, , shown]) => shown).map(([kind]) => kind));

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
  const [kinds, setKinds] = useState<Set<string>>(SHOWN_FIRST);
  const [kindMenu, setKindMenu] = useState(false);
  const [orderMenu, setOrderMenu] = useState(false);
  // The rail's list: every file, the canvases or the lists alone, or what is
  // assigned to the reader.
  const [place, setPlace] = useState<(typeof PLACES)[number][0] | "deleted">("all");
  // A frontline member makes no canvas (guest.ts).
  const frontline = useFrontline();
  const create = async () => {
    const answer = await acted("canvases.create");
    if (answer.ok) broadcast({ type: "open_canvas", file: String(answer.canvas_id) });
  };
  // Slack's orders: what the reader opened last, or what changed last.
  const [order, setOrder] = useState<"viewed" | "updated">("viewed");
  const [find, setFind] = useState("");
  const asked = useSoon(find.trim());
  const listed = place !== "assigned" && place !== "deleted";
  const read = useRead<Filed>(on && listed && (place !== "all" || kinds.size > 0) ? `${place === "all" ? [...kinds].join(",") : place}|${pill}|${order}|${asked}` : "", (cursor) =>
    readFiles({ types: place === "all" ? [...kinds].join(",") : place, query: asked, sort: order, ...(pill === "mine" ? { user: o.me } : {}) }, cursor),
  );
  useLive((event) => {
    if (on && (event.type === "file_deleted" || event.type === "file_change" || (event.type === "message" && event.files))) read.reload();
  });
  const shown = (useFresh(read.items) as Filed[]).filter((file) => pill !== "shared" || file.user !== o.me);
  // Who has it and, by the order, when they last opened it or it changed, as Slack's line says.
  const day = (at: number) => new Intl.DateTimeFormat(o.language, { month: "long", day: "numeric" }).format(new Date(at * 1000));
  const when = (file: Filed) => {
    const viewed = file.viewed ?? 0;
    if (order === "viewed" && viewed) return new Date(viewed * 1000).toDateString() === new Date().toDateString() ? t("viewedToday") : t("viewedOn", { day: day(viewed) });
    return t("updatedAgo", { when: agoWords(o.language, file.updated ?? file.created) });
  };
  const whose = (file: Filed) => (file.user === o.me ? t("meMark", { name: o.names[file.user] ?? file.user }) : (o.names[file.user] ?? file.user));
  const own = useFileSections();
  const { line, windows } = useFileTools(t, o.me);
  // A file kept in the list — starred, or in a section of the reader's —, opened as its kind opens, and taken out.
  const kept = (one: StarredFile, out: Word, take: () => void) => (
    <div key={one.id} role="listitem" className="m-files-recent" aria-current={o.open === one.id}>
      <button type="button" data-leads disabled={one.kind === "file" && !one.file}
        onClick={() => (one.kind !== "file" ? broadcast({ type: `open_${one.kind}`, file: one.id }) : one.file && openFile(one.file, o.names[one.file.user] ?? one.file.user))}>
        {one.kind === "list" ? <I.ListTable size={16} /> : one.kind === "canvas" ? <I.Canvas size={16} /> : <I.Files size={16} />}
        <span><EmojiWords text={one.title || t("untitled")} /></span>
      </button>
      <button type="button" className="m-icon-button" aria-label={t(out)} title={t(out)} onClick={take}><I.Close size={14} /></button>
    </div>
  );
  const list = on ? (
    <div className="m-dms">
      <div className="m-dms-head">
        <h1>{t("files")}</h1>
      </div>
      <div className="m-files-nav" role="list">
        {PLACES.map(([key, word, Icon]) => (
          <button key={key} type="button" role="listitem" data-leads aria-current={!o.open && place === key} onClick={() => (o.clearPage(), setPlace(key))}><Icon size={16} />{t(word)}</button>
        ))}
        <div className="m-files-nav-line" role="separator" />
        <button type="button" role="listitem" data-leads aria-current={!o.open && place === "deleted"} onClick={() => (o.clearPage(), setPlace("deleted"))}><I.Trash size={16} />{t("deletedFiles")}</button>
        <div className="m-files-nav-line" role="separator" />
        {(recent.shown.length > 0 || recent.failed) && <h2><I.Clock size={16} />{t("recentlyOpened")}</h2>}
        {recent.failed && <ReadFailed t={t} why={recent.failed.why} words={t("filesNotRead")} onRetry={recent.failed.again} />}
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
        {starred.files.length === 0 && !starred.failed && !starred.waiting && <p className="m-files-starred-help">{t("filesStarredHelp")}</p>}
        {starred.files.map((one) => kept(one, "unstarFile", () => void setListed("starred_files", one.id, false)))}
        {starred.failed && <ReadFailed t={t} why={starred.failed.why} words={t("filesNotRead")} onRetry={starred.failed.again} />}
        {own.sections.map((section) => (
          <FileSectionRows key={section.id} t={t} section={section} on={on} onDrop={() => own.drop(section.id)}
            row={(one) => kept(one, "removeFromSection", () => own.move(one.id, null))} />
        ))}
      </div>
    </div>
  ) : undefined;
  const page = on ? (
    <div className="m-page m-all-files">
      <div className="m-page-head">
        <h1>{t(place === "deleted" ? "deletedFiles" : PLACES.find(([key]) => key === place)![1])}</h1>
        {place === "deleted" && <span className="m-deleted-help">{t("deletedHelp")}</span>}
        {place === "canvas" && !frontline && <button type="button" className="m-green" onClick={() => void create()}><I.Plus size={14} /> {t("newCanvas")}</button>}
        {place !== "canvas" && place !== "deleted" && <NewList t={t} names={o.names} all={place === "all"} />}
      </div>
      {place === "deleted" ? <DeletedFiles t={t} language={o.language} /> : place === "assigned" ? <AssignedItems t={t} language={o.language} me={o.me} /> : (<>
      <label className="m-dms-find m-files-find">
        <I.Search size={14} />
        <input autoFocus={!narrow()} value={find} placeholder={t("searchFiles")} onChange={(event) => setFind(event.target.value)} />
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
                <div className="m-menu-line" role="separator" />
                <button type="button" role="menuitem" onClick={() => setKinds(new Set(KINDS.map(([kind]) => kind)))}><span>{t("kindsAll")}</span></button>
                <button type="button" role="menuitem" onClick={() => setKinds(new Set())}><span>{t("kindsNone")}</span></button>
                <button type="button" role="menuitem" disabled={[...SHOWN_FIRST()].join() === [...kinds].sort((a, c) => KINDS.findIndex(([one]) => one === a) - KINDS.findIndex(([one]) => one === c)).join()}
                  onClick={() => setKinds(SHOWN_FIRST())}><span>{t("kindsReset")}</span></button>
              </div>
            </>
          )}
        </span>}
        <span className="m-viewer-gap" />
        <span className="m-activity-filterholder">
          <button type="button" className="m-activity-chip" aria-pressed="true" aria-expanded={orderMenu} onClick={() => setOrderMenu(!orderMenu)}>
            {t(order === "viewed" ? "orderViewed" : "orderUpdated")} <I.Caret size={10} />
          </button>
          {orderMenu && (
            <Under label={t("orderBy")} onClose={() => setOrderMenu(false)}>
              {(["viewed", "updated"] as const).map((one) => (
                <button key={one} type="button" role="menuitemradio" aria-checked={order === one} onClick={() => (setOrderMenu(false), setOrder(one))}>
                  <span className="m-pick-check">{order === one && <I.Check size={14} />}</span>
                  <span>{t(one === "viewed" ? "orderViewed" : "orderUpdated")}</span>
                </button>
              ))}
            </Under>
          )}
        </span>
      </div>
      {shown.map((file) => GIVEN[file.mimetype] ? (
        <button key={file.id} type="button" className="m-files-line" onClick={() => broadcast({ type: `open_${GIVEN[file.mimetype]}`, file: file.id })}>
          <span className="m-file-mark">{GIVEN[file.mimetype] === "list" ? <I.ListTable size={18} /> : <I.Canvas size={18} />}</span>
          <span className="m-attached-words">
            <strong><EmojiWords text={file.title || t("untitled")} /></strong>
            <small>{whose(file)} · {when(file)}</small>
          </span>
        </button>
      ) : (
        <div key={file.id} className="m-files-line m-file-opens"
          onClick={(event) => !(event.target as HTMLElement).closest(".m-file-line-tools") && openFile(file, o.names[file.user] ?? file.user, new Date(file.created * 1000))}>
          <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>
          <span className="m-attached-words">
            <strong><EmojiWords text={file.title} /></strong>
            <small>{whose(file)} · {when(file)}</small>
          </span>
          <span className="m-viewer-gap" />
          {line(file, { sender: o.names[file.user] ?? file.user, at: new Date(file.created * 1000) })}
        </div>
      ))}
      <ReadEnd t={t} read={read} words={t("filesFailed")} />
      {shown.length === 0 && (kinds.size === 0 || (read.known && !read.left && !read.why)) && <p className="m-empty">{t(place === "list" ? "noLists" : place === "canvas" ? "noCanvases" : "noFilesShown")}</p>}
      </>)}
      {windows}
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), list, page };
}
