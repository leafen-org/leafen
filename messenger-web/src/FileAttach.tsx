// A file there is already picked for what is being written (+ › 파일): all the
// reader may open, by kind beside them with how many there are, those shared
// with them or their own, the last opened or changed first, found by name or
// words (FileFind.tsx). A press picks one, a second press or 삽입 puts it in; at its foot a new
// canvas or list, which opens among the Files, and a file of this computer.
import { useEffect, useState } from "react";

import { acted } from "./act";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { EmojiWords } from "./EmojiFace";
import { FileFace } from "./FileFace";
import { FileFind } from "./FileFind";
import { GIVEN_KINDS } from "./fileKinds";
import { seenWords } from "./fileSeen";
import * as I from "./icons";
import { emptyList } from "./list/templates";
import { broadcast } from "./liveBus";
import { ReadEnd } from "./ReadEnd";
import { readFiles, type Filed } from "./readFiles";
import { Under } from "./Under";
import { useRead } from "./useRead";
import type { Word, Words } from "./words";
import "./fileAttach.css";

const KINDS: [string, Word][] = [["canvas", "canvases"], ["list", "lists"], ["pdfs", "kindPdfs"], ["documents", "kindDocuments"], ["spreadsheets", "kindSpreadsheets"],
  ["presentations", "kindPresentations"], ["images", "kindImages"]];
const WHOSE = [["all", "all"], ["shared", "sharedWithMe"], ["mine", "createdByMe"]] as const;
const ORDERS = [["viewed", "orderViewed"], ["updated", "orderUpdated"]] as const;

// How many of each kind there are, asked once the files themselves are drawn.
function useCounts(find: string, ready: boolean) {
  const [counts, setCounts] = useState<Record<string, string>>({});
  useEffect(() => {
    if (!ready) return;
    let here = true;
    for (const [kind] of KINDS) void callMethod("files.list", { types: kind, query: find, count: "1" }).then((answer) => {
      if (here && answer.ok) setCounts((now) => ({ ...now, [kind]: `${answer.paging.total}${answer.paging.total_more ? "+" : ""}` }));
    });
    return () => void (here = false);
  }, [find, ready]);
  return counts;
}

export function FileAttach(props: { t: Words; language: string; names: Record<string, string>; me: string; onClose: () => void; onPick: (file: Filed) => void; onUpload: () => void }) {
  const { t, language, me } = props;
  const [find, setFind] = useState("");
  const [kind, setKind] = useState("");
  const [whose, setWhose] = useState<(typeof WHOSE)[number][0]>("all");
  const [order, setOrder] = useState<(typeof ORDERS)[number][0]>("viewed");
  const [picked, setPicked] = useState<Filed | null>(null);
  const [menu, setMenu] = useState<"" | "order" | "make">("");
  const args = { types: kind, query: find, sort: order, ...(whose === "mine" ? { user: me } : {}) };
  const read = useRead<Filed>(JSON.stringify(args), (cursor) => readFiles(args, cursor));
  const counts = useCounts(find, read.known);
  const shown = read.items.filter((one) => whose !== "shared" || one.user !== me);
  const put = (file: Filed) => (props.onClose(), props.onPick(file));
  const make = async (given: "canvas" | "list") => {
    setMenu("");
    const answer = given === "canvas" ? await acted("canvases.create", {}) : await acted("slackLists.create", emptyList(t));
    if (!answer.ok) return;
    props.onClose();
    broadcast("canvas_id" in answer ? { type: "open_canvas", file: answer.canvas_id, among: "files" } : { type: "open_list", file: answer.list_id, among: "files" });
  };
  const place = (one: string, word: Word, count?: string) => (
    <button key={one} type="button" role="tab" aria-selected={kind === one} onClick={() => (setKind(one), setPicked(null))}><span>{t(word)}</span>{count !== undefined && <small>{count}</small>}</button>
  );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-file-attach" role="dialog" aria-label={t("attachFile")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("attachFile")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <FileFind t={t} onFind={(words) => (setFind(words), setPicked(null))} onPick={put} />
        <div className="m-file-attach-body">
          <div className="m-file-attach-kinds" role="tablist" aria-orientation="vertical" aria-label={t("filesFilterBy")}>
            {place("", "allFiles")}
            {KINDS.map(([one, word]) => place(one, word, counts[one] ?? ""))}
          </div>
          <div className="m-file-attach-files">
            <div className="m-file-attach-bar">
              {WHOSE.map(([one, word]) => <button key={one} type="button" className="m-activity-chip" aria-pressed={whose === one} onClick={() => (setWhose(one), setPicked(null))}>{t(word)}</button>)}
              <span className="m-menu-holder">
                <button type="button" className="m-activity-chip" aria-expanded={menu === "order"} onClick={() => setMenu(menu === "order" ? "" : "order")}>{t(ORDERS.find(([one]) => one === order)![1])} <I.Caret size={10} /></button>
                {menu === "order" && (
                  <Under label={t("orderBy")} onClose={() => setMenu("")}>
                    {ORDERS.map(([one, word]) => (
                      <button key={one} type="button" role="menuitemradio" aria-checked={order === one} onClick={() => (setMenu(""), setOrder(one))}>
                        <span className="m-menu-check">{order === one && <I.Check size={14} />}</span><span>{t(word)}</span>
                      </button>
                    ))}
                  </Under>
                )}
              </span>
            </div>
            <div className="m-file-attach-list" role="listbox" aria-label={t("attachFile")}>
              {shown.map((one) => {
                const given = GIVEN_KINDS[one.mimetype];
                return (
                  <button key={one.id} type="button" role="option" aria-selected={picked?.id === one.id} className="m-files-line" onClick={() => setPicked(one)} onDoubleClick={() => put(one)}>
                    <FileFace file={one} />
                    <span className="m-attached-words">
                      <span className="m-files-title">
                        <strong><EmojiWords text={one.title || t(given === "list" ? "untitledList" : "untitled")} /></strong>
                        {one.template && <span className="m-template-badge">{t("templateBadge")}</span>}
                      </span>
                      <small>{[props.names[one.user], seenWords(t, language, one)].filter(Boolean).join(" · ")}</small>
                    </span>
                  </button>
                );
              })}
              <ReadEnd t={t} read={read} words={t("filesFailed")} />
              {read.known && !read.left && !read.why && shown.length === 0 && <p className="m-empty">{t("noFilesShown")}</p>}
            </div>
          </div>
        </div>
        <div className="m-modal-buttons">
          <span className="m-menu-holder">
            <button type="button" className="m-outline" aria-expanded={menu === "make"} onClick={() => setMenu(menu === "make" ? "" : "make")}><I.Plus size={16} /> {t("makeNew")}</button>
            {menu === "make" && (
              <Under label={t("makeNew")} role="menu" onClose={() => setMenu("")}>
                <button type="button" role="menuitem" onClick={() => void make("canvas")}><I.Canvas size={16} /><span>{t("canvas")}</span></button>
                <button type="button" role="menuitem" onClick={() => void make("list")}><I.ListTable size={16} /><span>{t("listWord")}</span></button>
              </Under>
            )}
          </span>
          <button type="button" className="m-outline" onClick={() => (props.onClose(), props.onUpload())}><I.CloudUpload size={16} /> {t("uploadFromComputer")}</button>
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!picked} onClick={() => picked && put(picked)}>{t("insertWord")}</button>
        </div>
      </div>
    </Over>
  );
}
