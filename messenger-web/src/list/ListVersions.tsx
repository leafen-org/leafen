// A list's versions, as a canvas's: each as it stood at the end of a while
// in which it was edited, who did last and when, and put back.
import { useEffect, useState } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { CellView, useList } from "./Cell";
import { columnsOf, worded, type Column, type Item, type View } from "./model";
import { clockShape } from "../myPrefs";

type Version = { version: number; title: string; edited: number; user?: string };
type State = { title: string; schema: Column[]; views: View[]; todo_mode: boolean; items: Item[] };

export function ListVersions(props: { id: string; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const read = useRead<Version>(props.id, async () => {
    const answer = await callMethod("slackLists.versions.list", { list_id: props.id });
    return answer.ok ? { items: (answer.versions as Version[]) ?? [], next: "" } : { why: answer.error };
  });
  const [chosen, setChosen] = useState<number | null>(null);
  const at = chosen ?? read.items[0]?.version ?? null;
  const [shown, setShown] = useState<State | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (at === null) return;
    let alive = true;
    setWhy("");
    void callMethod("slackLists.versions.get", { list_id: props.id, version: String(at) }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(answer.error);
      setShown(answer as unknown as State);
    });
    return () => {
      alive = false;
    };
  }, [at, props.id, turn]);
  const columns = shown ? columnsOf(shown.views[0] ?? ({ columns: [] } as unknown as View), shown.schema, shown.todo_mode) : [];
  const when = (seconds: number) => new Intl.DateTimeFormat(list.language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(seconds * 1000));
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-list-versions" role="dialog" aria-label={t("seeVersions")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("seeVersions")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-list-versions-body">
          <div className="m-list-version">
            {why ? (
              <ReadFailed t={t} why={why} words={t("listFailed")} onRetry={() => setTurn((n) => n + 1)} />
            ) : shown ? (
              <>
                <h3>{shown.title}</h3>
                <table>
                  <thead><tr>{columns.map((column) => <th key={column.id}>{worded(t, column).name}</th>)}</tr></thead>
                  {/* A long one by its first lines: enough to know it by. */}
                  <tbody>{shown.items.slice(0, 200).map((item) => <tr key={item.id}>{columns.map((column) => <td key={column.id}><CellView column={column} item={item} /></td>)}</tr>)}</tbody>
                </table>
                {shown.items.length > 200 && <p className="m-menu-note">{t("moreItems", { count: shown.items.length - 200 })}</p>}
              </>
            ) : null}
          </div>
          <nav aria-label={t("seeVersions")}>
            {read.items.map((one) => (
              <button key={one.version} type="button" aria-current={one.version === at} onClick={() => setChosen(one.version)}>
                <strong>{when(one.edited)}</strong>
                <small>{list.named.users[one.user ?? ""] ?? ""}</small>
              </button>
            ))}
            <ReadEnd t={t} read={read} words={t("versionsFailed")} />
            {read.known && read.items.length === 0 && <p className="m-empty">{t("noVersions")}</p>}
          </nav>
        </div>
        {list.writes && at !== null && (
          <div className="m-modal-buttons">
            <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => void act("slackLists.versions.restore", { list_id: props.id, version: String(at) }).then((went) => went && props.onClose())}>{t("restoreVersion")}</button>
          </div>
        )}
      </div>
    </Over>
  );
}
