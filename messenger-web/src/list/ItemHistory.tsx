// An item's history at the list's right, "내역 보기": each change made to its
// fields, the newest first — who made it, how long ago — and the fields as that
// change set them.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { callMethod } from "../api";
import type { ListItemChange } from "../listsWire.generated";
import { Avatar } from "../ui";
import { useRead } from "../useRead";
import { fromNow } from "../useTodos";
import { CellView, useList } from "./Cell";
import { primaryOf, worded, type Column, type Item } from "./model";

type Change = ListItemChange;

export function ItemHistory(props: { item: Item; columns: Column[]; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const read = useRead<Change>(`${list.id}|${props.item.id}`, async (cursor) => {
    const answer = await callMethod("slackLists.items.history", { list_id: list.id, id: props.item.id, ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    return { items: (answer.changes as Change[]) ?? [], next: (answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "" };
  });
  const name = primaryOf(props.columns);
  return (
    <aside className="m-item-pane m-item-history" aria-label={t("versionHistory")}>
      <div className="m-dialog-head">
        <h2>{t("versionHistory")}</h2>
        <span className="m-item-talk-of">
          <I.ListTable size={14} />
          {props.item.cells[name.id] === undefined ? t("untitledItem") : <CellView column={name} item={props.item} />}
        </span>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <div className="m-item-body">
        {read.why && <ReadFailed t={t} why={read.why} words={t("itemHistoryFailed")} onRetry={read.again} />}
        <ol className="m-item-changes">
          {read.items.map((change, at) => {
            const who = list.named.users[change.user] ?? "";
            // The cells this change set, as the item would show them then.
            const then: Item = { ...props.item, cells: Object.fromEntries(Object.entries(change.cells).filter(([, value]) => value !== null)) };
            const fields = props.columns.filter((column) => column.id in change.cells);
            return (
              <li key={`${change.date}-${at}`}>
                <p>
                  <Avatar name={who} size={20} id={change.user} />
                  <span>{sentencePlaces({ who: <strong>{who}</strong> }, (at) => t("itemEditedBy", at))}</span>
                  <small>{fromNow(list.language, change.date)}</small>
                </p>
                <div className="m-item-change">
                  {fields.map((column) => (
                    <div key={column.id}>
                      <small>{worded(t, column).name}</small>
                      {then.cells[column.id] === undefined ? <span className="m-cell-blank">{t("emptyField")}</span> : <CellView column={column} item={then} whole />}
                    </div>
                  ))}
                </div>
              </li>
            );
          })}
        </ol>
        <ReadEnd t={t} read={read} words={t("itemHistoryFailed")} />
        {read.known && !read.why && read.items.length === 0 && <p className="m-empty">{t("itemHistoryNone")}</p>}
      </div>
    </aside>
  );
}
