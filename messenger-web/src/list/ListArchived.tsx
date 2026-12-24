// A list's items put away, "보관 항목 보기": not a window but the list itself
// turned to them — its title marked so, the items it put away under a search,
// each named so and dimmed, read-only, its own menu putting it back or deleting
// it; with none, a word and a way back; and a band along its foot saying what
// is shown, with the way back to the list.
import { useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { AtPointer } from "../Under";
import { useRead } from "../useRead";
import { CellView, useList } from "./Cell";
import { useLineWindow } from "./lineWindow";
import { widthOf, type Column, type Item, type View } from "./model";
import { readItems, type ListEdits } from "./useListData";
import "./archived.css";

// A line 48 high, as the list's own.
const LINE = 48;

export function ListArchived(props: { id: string; title: string; columns: Column[]; view: View; edits: ListEdits; onOpen: (item: Item) => void; onBack: () => void }) {
  const list = useList();
  const { t } = list;
  const [find, setFind] = useState("");
  const [menu, setMenu] = useState<{ item: Item; at: { x: number; y: number } } | null>(null);
  const read = useRead<Item>(`archived|${props.id}`, async () => {
    const answer = await readItems(props.id, true);
    return "why" in answer ? answer : { items: answer.items, next: "" };
  });
  // One put back or away, deleted or put back since: read as they are now.
  useLive((event) => {
    if ((event.type === "list_items_changed" || (event.type === "list_changed" && event.whole)) && event.list_id === props.id) read.reload();
  });
  const name = props.columns.find((column) => column.is_primary_column) ?? props.columns[0];
  const wanted = find.trim().toLowerCase();
  const shown = read.items.filter((item) => !wanted || JSON.stringify(item.cells[name?.id ?? ""] ?? "").toLowerCase().includes(wanted));
  // Only the lines in sight are drawn, however many were put away.
  const box = useRef<HTMLDivElement>(null);
  const sight = useLineWindow(box, shown.map((item) => item.id), LINE, false);
  const widths = new Map((props.view.columns ?? []).map((column) => [column.id, column.width]));
  const grid = { gridTemplateColumns: `${props.columns.map((column) => `${widths.get(column.id) ?? widthOf(column)}px`).join(" ")}` };
  const link = (item: Item) => `${list.link}${list.link.includes("?") ? "&" : "?"}record_id=${encodeURIComponent(item.id)}`;
  const one = (words: string, run: () => void, Icon?: typeof I.Plus, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setMenu(null), run())}>
      {Icon && <Icon size={16} />}
      <span>{words}</span>
    </button>
  );
  const none = read.known && !read.why && read.items.length === 0;
  return (
    <div className="m-archived-view">
      <h1 className="m-archived-view-title">{t("archivedTitle", { title: props.title || t("untitledList") })}</h1>
      {read.why && <ReadFailed t={t} why={read.why} words={t("listFailed")} onRetry={read.again} />}
      {none ? (
        <div className="m-archived-view-none" role="alert">
          <span className="m-archived-view-mark" aria-hidden="true"><I.Archive size={28} /></span>
          <p>{t("noArchivedItems")}</p>
          <button type="button" className="m-outline" onClick={props.onBack}>{t("archivedBackButton")}</button>
        </div>
      ) : (
        <>
          <label className="m-archived-view-find">
            <I.Search size={16} />
            <input value={find} placeholder={t("typeToSearch")} onChange={(event) => setFind(event.target.value)} />
          </label>
          <div ref={box} className="m-list-table m-archived-view-table" role="grid" aria-label={t("archivedItems")} aria-rowcount={shown.length} aria-busy={!read.known}>
            <div className="m-list-line m-list-heads" role="row" style={grid}>
              {props.columns.map((column) => (
                <div key={column.id} role="columnheader" className="m-list-head"><span className="m-archived-view-head">{column.name}</span></div>
              ))}
            </div>
            <div style={{ height: sight.above }} />
            {shown.slice(sight.first, sight.last).map((item) => (
              <div key={item.id} data-line={item.id} role="row" className="m-list-line" style={grid} data-open={menu?.item.id === item.id ? "" : undefined}
                onContextMenu={(event) => (event.preventDefault(), setMenu({ item, at: { x: event.clientX, y: event.clientY } }))}>
                {props.columns.map((column) => (
                  <div key={column.id} role="gridcell" className={`m-cell${column.is_primary_column ? " m-cell-name" : ""}`}>
                    <span className="m-cell-value">
                      {column.is_primary_column ? (
                        <span className="m-archived-view-name">
                          {sentencePlaces({ name: <CellView column={column} item={item} /> },
                            (at) => t("archivedItemName", item.cells[column.id] === undefined ? { name: t("untitledItem") } : at),
                            (words) => <span className="m-archived-view-words">{words}</span>)}
                        </span>
                      ) : <CellView column={column} item={item} />}
                    </span>
                  </div>
                ))}
              </div>
            ))}
            <div style={{ height: sight.below }} />
          </div>
        </>
      )}
      <div className="m-archived-view-band" role="status">
        <strong>{t("archivedViewing")}</strong> <button type="button" className="m-link-button" onClick={props.onBack}>{t("archivedBack")}</button>
      </div>
      {menu && (
        <AtPointer at={menu.at} label={t("itemMenu")} className="m-item-menu" onClose={() => setMenu(null)}>
          {one(t("openItem"), () => props.onOpen(menu.item), I.SidePane)}
          {one(t("copyItemLink"), () => void copyText(link(menu.item)).then((copied) => copied && list.say(t("linkCopied"))), I.LinkIcon)}
          {list.writes && <div className="m-menu-line" role="separator" />}
          {list.writes && one(t("restoreItem"), () => void props.edits.archive([menu.item.id], false))}
          {list.writes && one(t("deleteItem"), () => void props.edits.remove([menu.item.id]), undefined, true)}
        </AtPointer>
      )}
    </div>
  );
}
