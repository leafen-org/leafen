// The Files tab of the rail: in the sidebar's place its list ("파일" — 모든
// 파일), beside it "모든 파일": a search field, pills (전체 · 내가 만든 항목 ·
// 나와 공유한 항목), the kinds shown (spreadsheets, presentations and PDFs on
// by default, audio, video, images, snippets and email off; 모두 선택 · 모두
// 지우기 · 필터 재설정) and the order (최근에 확인함 · 마지막으로 업데이트함),
// then a line per file (its mark, name, who and when they last opened it or it
// changed; a canvas's and a list's face, ☆ and ⋮ — GivenLine.tsx —, any other's
// download, ☆ and ⋮); the canvases and the lists alone, the lists' items
// assigned to the reader, and 삭제됨 (DeletedFiles.tsx); under them those
// opened last, the one open beside marked.
import { useState } from "react";

import { AssignedItems } from "./AssignedItems";
import { agoWords, DeletedFiles } from "./DeletedFiles";
import { EmojiWords } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import { openFile } from "./fileOpening";
import { FileFind } from "./FileFind";
import { FileSectionRows, useFileSections } from "./FileSections";
import { useFileTools } from "./FileTools";
import { GivenLine, type GivenAround } from "./GivenLine";
import { useFrontline } from "./guest";
import { FilesBulkBar, FileTick } from "./FilesBulk";
import { FileTemplatesRow } from "./FileTemplatesRow";
import { FileKindsPick, kindsAtFirst } from "./FileKindsPick";
import { fileFilterArgs, fileFiltersUsed, FilesFilterWindow, noFileFilters, type FileFilters } from "./FilesFilterWindow";
import type { Channel, Group, Person } from "./Frame";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { setListed } from "./myPrefs";
import { makeCanvas, makeList, NewThing } from "./NewList";
import { narrow } from "./phone";
import { peopleNames } from "./sidebar";
import { Avatar } from "./ui";
import { ReadEnd } from "./ReadEnd";
import { readFiles, type Filed } from "./readFiles";
import { GIVEN_KINDS as GIVEN, kindOf, markOf } from "./fileKinds";
import { useFresh } from "./useFresh";
import { useRead } from "./useRead";
import { useRecentGiven } from "./useRecentGiven";
import { Under } from "./Under";
import { useStarredFiles, type StarredFile } from "./useStarredFiles";
import type { Word } from "./words";

const PLACES = [
  ["all", "allFiles", I.Files],
  ["canvas", "canvases", I.Canvas],
  ["list", "lists", I.ListTable],
  ["assigned", "assignedToMe", I.CheckCircle],
] as const;

export function useFilesTab(o: GivenAround & { language: string; open: string; clearPage: () => void; sidebar: { channels: Channel[]; people: Person[]; talks: Person[]; groups: Group[] } }) {
  const { t } = o;
  const [on, setOn] = useState(false);
  const recent = useRecentGiven(on, o.open);
  const starred = useStarredFiles(on);
  const [pill, setPill] = useState<"all" | "mine" | "shared">("all");
  const [kinds, setKinds] = useState(kindsAtFirst);
  const [orderMenu, setOrderMenu] = useState(false);
  const [adding, setAdding] = useState(false);
  // The list's ⚙ and its bulk management: the files ticked, by their IDs.
  const [gear, setGear] = useState(false);
  const [bulk, setBulk] = useState<string[] | null>(null);
  const tick = (id: string) => setBulk((now) => now && (now.includes(id) ? now.filter((one) => one !== id) : [...now, id]));
  // The rail's list: every file, the canvases or the lists alone, or what is
  // assigned to the reader.
  const [place, setPlace] = useState<(typeof PLACES)[number][0] | "deleted">("all");
  // A frontline member makes no canvas (guest.ts).
  const frontline = useFrontline();
  // The orders: what the reader opened last, or what changed last; with
  // filters, as a search orders, the most relevant or what changed last.
  const [order, setOrder] = useState<"viewed" | "updated" | "relevant">("viewed");
  const [filters, setFilters] = useState<FileFilters>(noFileFilters);
  const [filtering, setFiltering] = useState(false);
  const used = fileFiltersUsed(filters);
  const [find, setFind] = useState("");
  const asked = find.trim();
  const listed = place !== "assigned" && place !== "deleted";
  const args = { types: place === "all" ? [...kinds].join(",") : place, query: asked, sort: order === "relevant" ? "" : order, ...fileFilterArgs(filters),
    ...(pill === "mine" ? { user: o.me } : {}) };
  const read = useRead<Filed>(on && listed && (place !== "all" || kinds.size > 0) ? JSON.stringify(args) : "", (cursor) => readFiles(args, cursor));
  // Filters in use order what is found as a search does, and none any more, by what the reader opened.
  const filtered = (next: FileFilters) => {
    setFiltering(false);
    setFilters(next);
    if ((fileFiltersUsed(next) > 0) !== (used > 0)) setOrder(fileFiltersUsed(next) > 0 ? "updated" : "viewed");
  };
  const orders = used > 0 ? (["relevant", "updated"] as const) : (["viewed", "updated"] as const);
  const orderWord = (one: typeof order) => t(one === "viewed" ? "orderViewed" : one === "updated" ? "orderUpdated" : "orderRelevant");
  const { sidebar } = o;
  const people = sidebar.people.filter((one) => !one.bot).map((one) => ({ id: one.id, name: one.id === o.me ? t("meMark", { name: one.name }) : one.name,
    icon: <Avatar name={one.name} size={20} id={one.id} /> }));
  const places = [
    ...sidebar.channels.map((one) => ({ id: one.id, name: one.name, icon: one.isPrivate ? <I.Lock size={14} /> : <I.Hash size={14} /> })),
    ...sidebar.talks.filter((one) => one.conversation).map((one) => ({ id: one.conversation!, name: one.name, icon: <Avatar name={one.name} size={20} id={one.id} /> })),
    ...sidebar.groups.map((one) => ({ id: one.id, name: one.name || peopleNames(one.people), icon: <I.People size={14} /> })),
  ];
  useLive((event) => {
    if (on && (event.type === "file_deleted" || event.type === "file_change" || (event.type === "message" && event.files))) read.reload();
  });
  const shown = (useFresh(read.items) as Filed[]).filter((file) => pill !== "shared" || file.user !== o.me);
  // Who has it and, by the order, when they last opened it or it changed.
  const day = (at: number) => new Intl.DateTimeFormat(o.language, { month: "long", day: "numeric" }).format(new Date(at * 1000));
  const when = (file: Filed) => {
    const viewed = file.viewed ?? 0;
    if (order === "viewed" && viewed) return new Date(viewed * 1000).toDateString() === new Date().toDateString() ? t("viewedToday") : t("viewedOn", { day: day(viewed) });
    return t("updatedAgo", { when: agoWords(o.language, file.updated ?? file.created) });
  };
  // A canvas's line says, last, how long it takes to read.
  const reading = (file: Filed) => (file.minutes ? ` · ${t("minutesToRead", { count: file.minutes })}` : "");
  const whose = (file: Filed) => (file.user === o.me ? t("meMark", { name: o.names[file.user] ?? file.user }) : (o.names[file.user] ?? file.user));
  const own = useFileSections();
  const { line, windows } = useFileTools(t, o.me);
  // A file kept in the list — starred, or in a section of the reader's —, opened as its kind opens, and taken out.
  const kept = (one: StarredFile, out: Word, take: () => void) => (
    <div key={one.id} role="listitem" className="m-files-recent" aria-current={o.open === one.id}>
      {bulk && <FileTick t={t} on={bulk.includes(one.id)} name={one.title || t("untitled")} onChange={() => tick(one.id)} />}
      <button type="button" data-leads disabled={!bulk && one.kind === "file" && !one.file}
        onClick={() => (bulk ? tick(one.id) : one.kind !== "file" ? broadcast({ type: `open_${one.kind}`, file: one.id })
          : one.file && openFile(one.file, o.names[one.file.user] ?? one.file.user))}>
        {one.kind === "list" ? <I.ListTable size={16} /> : one.kind === "canvas" ? <I.Canvas size={16} /> : <I.Files size={16} />}
        <span><EmojiWords text={one.title || t("untitled")} /></span>
      </button>
      {!bulk && <button type="button" className="m-icon-button" aria-label={t(out)} title={t(out)} onClick={take}><I.Close size={14} /></button>}
    </div>
  );
  const add = (word: Word, about: Word, Icon: typeof I.Plus, run: () => void) => (
    <button type="button" role="menuitem" onClick={() => (setAdding(false), run())}><Icon size={18} /><span><strong>{t(word)}</strong><small>{t(about)}</small></span></button>
  );
  const list = on ? (
    <div className="m-dms m-files-tab-list">
      <div className="m-dms-head">
        <h1>{t("files")}</h1>
        {/* The ⚙ there: managing its files together. */}
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreOptions")} title={t("moreOptions")} aria-haspopup="menu" aria-expanded={gear}
            onClick={() => setGear(!gear)}><I.Gear size={16} /></button>
          {gear && (
            <Under label={t("moreOptions")} className="m-files-gear" onClose={() => setGear(false)}>
              <button type="button" role="menuitem" onClick={() => (setGear(false), setBulk([]))}><span>{t("filesBulkManage")}</span></button>
            </Under>
          )}
        </span>
        {/* The "+" there: a canvas, a list, a section of files. */}
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("filesAdd")} title={t("filesAdd")} aria-haspopup="menu" aria-expanded={adding} onClick={() => setAdding(!adding)}><I.Plus size={18} /></button>
          {adding && (
            <Under label={t("filesAdd")} className="m-files-add" onClose={() => setAdding(false)}>
              <div role="menu">
                {!frontline && add("filesAddCanvas", "filesAddCanvasAbout", I.Canvas, () => void makeCanvas())}
                {!frontline && add("filesAddList", "filesAddListAbout", I.ListTable, () => void makeList(t))}
                {add("filesAddSection", "filesAddSectionAbout", I.Folder, () => broadcast({ type: "new_file_section" }))}
              </div>
            </Under>
          )}
        </span>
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
            {bulk && <FileTick t={t} on={bulk.includes(one.id)} name={one.title || t("untitled")} onChange={() => tick(one.id)} />}
            <button type="button" data-leads onClick={() => (bulk ? tick(one.id) : broadcast({ type: `open_${one.kind}`, file: one.id }))}>
              {one.kind === "list" ? <I.ListTable size={16} /> : <I.Canvas size={16} />}
              <span><EmojiWords text={one.title || t("untitled")} /></span>
            </button>
            {!bulk && (
              <button type="button" className="m-icon-button" aria-label={t("removeRecent")} title={t("removeRecent")} onClick={() => (recent.remove(one.id), o.open === one.id && o.clearPage())}>
                <I.Close size={14} />
              </button>
            )}
          </div>
        ))}
        {/* "Starred": the files the reader starred (☆), or how to. */}
        <h2><I.Star size={16} />{t("filesStarred")}</h2>
        {starred.files.length === 0 && !starred.failed && !starred.waiting && <p className="m-files-starred-help">{t("filesStarredHelp")}</p>}
        {starred.files.map((one) => kept(one, "unstarFile", () => void setListed("starred_files", one.id, false)))}
        {starred.failed && <ReadFailed t={t} why={starred.failed.why} words={t("filesNotRead")} onRetry={starred.failed.again} />}
        {own.sections.map((section) => (
          <FileSectionRows key={section.id} t={t} section={section} on={on} onDrop={() => own.drop(section.id)}
            row={(one) => kept(one, "removeFromSection", () => own.move(one.id, null))} />
        ))}
      </div>
      {bulk && <FilesBulkBar t={t} chosen={bulk} onClear={() => setBulk([])} onDone={() => setBulk(null)} />}
    </div>
  ) : undefined;
  // A canvas or a list opens in its own place, any other file as its kind opens.
  const pressed = (file: Filed) => {
    if (GIVEN[file.mimetype]) broadcast({ type: `open_${GIVEN[file.mimetype]}`, file: file.id });
    else openFile(file, o.names[file.user] ?? file.user, new Date(file.created * 1000));
  };
  const page = on ? (
    <div className="m-page m-all-files">
      <div className="m-page-head">
        <h1>{t(place === "deleted" ? "deletedFiles" : PLACES.find(([key]) => key === place)![1])}</h1>
        {place === "deleted" && <span className="m-deleted-help">{t("deletedHelp")}</span>}
        {place !== "deleted" && <NewThing t={t} names={o.names} kind={place === "assigned" ? "list" : place} />}
      </div>
      {place === "deleted" ? <DeletedFiles t={t} language={o.language} /> : place === "assigned" ? <AssignedItems t={t} language={o.language} me={o.me} /> : (<>
      <FileFind t={t} label={t(place === "canvas" ? "filesSearchCanvases" : place === "list" ? "filesSearchLists" : "searchFiles")}
        among={place === "all" ? undefined : { types: place }} still={narrow()} onFind={setFind} onPick={pressed} />
      {(place === "canvas" || place === "list") && !frontline && <FileTemplatesRow key={place} t={t} names={o.names} kind={place} />}
      <div className="m-files-bar">
        {(["all", "mine", "shared"] as const).map((one) => (
          <button key={one} type="button" className="m-activity-chip" aria-pressed={pill === one} onClick={() => setPill(one)}>
            {t(one === "all" ? "all" : one === "mine" ? "createdByMe" : "sharedWithMe")}
          </button>
        ))}
        <span className="m-viewer-gap" />
        {place === "all" && <FileKindsPick t={t} kinds={kinds} onKinds={setKinds} />}
        <span className="m-activity-filterholder">
          <button type="button" className="m-activity-chip" aria-pressed="true" aria-expanded={orderMenu} onClick={() => setOrderMenu(!orderMenu)}>
            {orderWord(order)} <I.Caret size={10} />
          </button>
          {orderMenu && (
            <Under label={t("orderBy")} onClose={() => setOrderMenu(false)}>
              {orders.map((one) => (
                <button key={one} type="button" role="menuitemradio" aria-checked={order === one} onClick={() => (setOrderMenu(false), setOrder(one))}>
                  <span className="m-pick-check">{order === one && <I.Check size={14} />}</span>
                  <span>{orderWord(one)}</span>
                </button>
              ))}
            </Under>
          )}
        </span>
        {/* 필터링 기준, at the end of the bar: how many are in use, once any are. */}
        <button type="button" className="m-activity-chip m-files-filter" aria-pressed={used > 0} aria-label={t("huddlesFilters")}
          title={used ? undefined : t("huddlesFilters")} onClick={() => setFiltering(true)}>
          <I.Sliders size={16} />{used > 0 && <span>{t("filesFiltersUsed", { count: used })}</span>}
        </button>
      </div>
      {filtering && <FilesFilterWindow t={t} language={o.language} filters={filters} people={people} places={places} onClose={() => setFiltering(false)} onApply={filtered} />}
      {shown.length > 0 && <div className="m-files-box">{shown.map((file) => GIVEN[file.mimetype] ? (
        <GivenLine key={file.id} {...o} file={file} kind={GIVEN[file.mimetype]!} about={`${whose(file)} · ${when(file)}${reading(file)}`} />
      ) : (
        <div key={file.id} className="m-files-line m-file-opens"
          onClick={(event) => !(event.target as HTMLElement).closest(".m-file-line-tools") && pressed(file)}>
          <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>
          <span className="m-attached-words">
            <strong><EmojiWords text={file.title} /></strong>
            <small>{whose(file)} · {when(file)}</small>
          </span>
          <span className="m-viewer-gap" />
          {line(file, { sender: o.names[file.user] ?? file.user, at: new Date(file.created * 1000) })}
        </div>
      ))}</div>}
      <ReadEnd t={t} read={read} words={t("filesFailed")} />
      {shown.length === 0 && (kinds.size === 0 || (read.known && !read.left && !read.why)) && <p className="m-empty">{t(place === "list" ? "noLists" : place === "canvas" ? "noCanvases" : "noFilesShown")}</p>}
      </>)}
      {windows}
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), list, page };
}
