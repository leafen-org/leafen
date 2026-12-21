// "나에게 할당됨": the items assigned to the reader in every list they may
// open, each opening in its list.
import { useState } from "react";

import { callMethod } from "./api";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { ReadEnd } from "./ReadEnd";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Field = { column_id: string; key: string; text?: string; date?: string[] };
type Assigned = { id: string; list_id: string; fields: Field[]; list: string; name: string; due: string };

export function AssignedItems(props: { t: Words; language: string; me: string }) {
  const { t } = props;
  const [done, setDone] = useState(false);
  const read = useRead<Assigned>(`${done}`, async (cursor) => {
    const answer = await callMethod("slackLists.items.assigned", { completed: String(done), ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    const lists = answer.lists as Record<string, { title: string; schema: { id: string; type: string; is_primary_column: boolean }[] }>;
    const items = (answer.items as Omit<Assigned, "list" | "name" | "due">[]).map((item) => {
      const list = lists[item.list_id];
      const of = (wanted: (column: { type: string; is_primary_column: boolean }) => boolean) => item.fields.find((field) => field.column_id === list?.schema.find(wanted)?.id);
      return { ...item, list: list?.title ?? "", name: of((column) => column.is_primary_column)?.text ?? "", due: of((column) => column.type === "todo_due_date")?.date?.[0] ?? "" };
    });
    return { items, next: (answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "" };
  });
  useLive((event) => event.type === "activity_changed" && read.reload());
  return (
    <>
      <div className="m-files-bar">
        <button type="button" className="m-activity-chip" aria-pressed={!done} onClick={() => setDone(false)}>{t("openItems")}</button>
        <button type="button" className="m-activity-chip" aria-pressed={done} onClick={() => setDone(true)}>{t("all")}</button>
      </div>
      {read.items.map((item) => (
        <button key={item.id} type="button" className="m-files-line" onClick={() => broadcast({ type: "open_list", file: item.list_id, item: item.id })}>
          <span className="m-file-mark"><I.Checklist size={18} /></span>
          <span className="m-attached-words">
            <strong>{item.name || t("untitledItem")}</strong>
            <small>{item.list || t("untitledList")}{item.due && ` · ${new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric" }).format(new Date(`${item.due.split(":")[0]}T00:00:00`))}`}</small>
          </span>
        </button>
      ))}
      <ReadEnd t={t} read={read} words={t("assignedFailed")} />
      {read.known && !read.left && !read.why && read.items.length === 0 && <p className="m-empty">{t("noAssignedItems")}</p>}
    </>
  );
}
