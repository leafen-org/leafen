// A list on the screen, as Slack's: its title and what it is for, its views,
// the items of the one shown as a table or a board, and an item opened at
// its right. Loaded apart from the messenger's screens, as it is opened.
import { useEffect, useMemo, useRef, useState } from "react";

import "./list.css";
import "./listTools.css";
import { act } from "../act";
import { Confirm } from "../Confirm";
import { ReadFailed } from "../FailedLine";
import { useComments } from "../Comments";
import * as I from "../icons";
import { useGivenTitle } from "../useTabTitle";
import type { Word, Words } from "../words";
import { given, ListContext, type ListContextValue } from "./Cell";
import { FieldDialog } from "./FieldDialog";
import { ItemPane } from "./ItemPane";
import { ListBoard } from "./ListBoard";
import { ListDetails, ListHead } from "./ListHead";
import type { ListWhat } from "./ListMenu";
import { ListTable } from "./ListTable";
import { HOLDS, canGroup, columnsOf, groupsOf, isTask, primaryOf, shownOf, worded, type Choice, type Column, type Item, type View } from "./model";
import { useListData, type CellValue } from "./useListData";
import { ViewTools } from "./ViewTools";


export type ListProps = {
  t: Words;
  language: string;
  id: string;
  me: string;
  // The item its link names.
  item?: string;
  names: Record<string, string>;
  channels: { id: string; name: string }[];
  channelName: (id: string) => string | undefined;
  openPerson: (id: string) => void;
  openChannel: (id: string) => void;
  openAddress: (address: string) => void;
  openCanvas: (id: string) => void;
  // Opens a workflow in its builder (the list's "워크플로").
  openWorkflow: (id: string) => void;
  say: (text: string) => void;
  onGone: () => void;
  // On a page of its own, not a conversation's tab.
  alone?: boolean;
};

export default function ListPane(props: ListProps) {
  const { t } = props;
  const { data, why, again, blind, setBlind, ...edits } = useListData(props.id, props.onGone);
  const [viewID, setViewID] = useState("");
  // A view as the reader changed it, for them alone until it is saved.
  const [mine, setMine] = useState<Record<string, View>>({});
  const [find, setFind] = useState("");
  const [opened, setOpened] = useState(props.item ?? "");
  const [field, setField] = useState<Column | "new" | null>(null);
  const [head, setHead] = useState("");
  const [what, setWhat] = useState<ListWhat>("");
  const [details, setDetails] = useState(false);
  const named = useMemo(() => ({ users: props.names, channels: props.channelName }), [props.names, props.channelName]);

  const info = data?.info;
  const comments = useComments(props.id);
  useGivenTitle(props.alone && info ? info.title || t("untitledList") : undefined);
  // The columns a list begins with read in the reader's language until
  // someone names them.
  const columns = useMemo(() => {
    return (info?.list_metadata.schema ?? []).map((column) => worded(t, column));
  }, [info?.list_metadata.schema, t]);
  const tasks = info?.list_metadata.todo_mode ?? false;
  const views = info?.list_metadata.views ?? [];
  const saved = views.find((one) => one.id === viewID) ?? views[0];
  const view = saved && (mine[saved.id] ?? saved);
  const items = data?.items ?? [];
  const shown = useMemo(() => (view ? shownOf(view, items, columns, named, find) : []), [view, items, columns, named, find]);
  const children = useMemo(() => {
    const under = new Map<string, Item[]>();
    for (const item of items) if (item.parent_record_id) under.set(item.parent_record_id, [...(under.get(item.parent_record_id) ?? []), item]);
    return under;
  }, [items]);
  const by = columns.find((column) => column.id === view?.group_by && canGroup(column)) ?? (view?.type === "board" ? columns.find(canGroup) : undefined);
  const groups = useMemo(() => (by ? groupsOf(by, shown, named, t(HOLDS[by.type] === "checkbox" ? "uncheckedWord" : "noneOfIt", { name: by.name }), t("checkedWord")) : null), [by, shown, named]);
  const writes = Boolean(info && info.access !== "read");

  const list = useMemo<ListContextValue>(
    () => ({
      t,
      language: props.language,
      me: props.me,
      named,
      channels: props.channels,
      writes,
      openPerson: props.openPerson,
      openChannel: props.openChannel,
      openAddress: props.openAddress,
      openCanvas: props.openCanvas,
      save: edits.setCell,
      addChoice: async (column, label): Promise<Choice | null> => {
        const colors = ["red", "orange", "yellow", "green", "cyan", "blue", "purple", "pink"];
        const choices = column.options?.choices ?? [];
        const made = await edits.editColumn("update", { ...column, options: { ...column.options, choices: [...choices, { value: "", label, color: colors[choices.length % colors.length] }] } });
        return made?.options?.choices?.find((choice) => choice.label === label) ?? null;
      },
    }),
    [t, props.language, props.me, named, props.channels, writes, props.id],
  );
  // The item asked for opens once the list is read.
  useEffect(() => setOpened(props.item ?? ""), [props.item, props.id]);

  if (!data && why)
    return <div className="m-canvas">{why === "list_not_found" ? <p className="m-empty">{t("listNotFound")}</p> : <ReadFailed t={t} why={why} words={t("listFailed")} onRetry={again} />}</div>;
  if (!data || !info || !saved || !view) return <div className="m-canvas" aria-busy="true"><div className="m-older" /></div>;

  const visible = columnsOf(view, columns, tasks);
  const usable = columns.filter((column) => tasks || !isTask(column));
  const completed = tasks ? columns.find((column) => column.type === "todo_completed") : undefined;
  const change = (next: View) => setMine((now) => ({ ...now, [saved.id]: next }));
  const drop = () => setMine(({ [saved.id]: _gone, ...rest }) => rest);
  const order = groups ? groups.flatMap((group) => group.items) : shown;
  const item = items.find((one) => one.id === opened);
  const among = item?.parent_record_id ? (children.get(item.parent_record_id) ?? []) : order;
  const at = among.findIndex((one) => one.id === opened);
  // A new item takes what its group says, so it stands where it was added.
  const add = (group: string, name?: string) => {
    const fields: { column: Column; given: CellValue }[] = [];
    const titled = name ? given(primaryOf(columns), name) : null;
    if (titled) fields.push({ column: primaryOf(columns), given: titled.given });
    if (by && group) {
      const holds = HOLDS[by.type]!;
      fields.push({ column: by, given: holds === "checkbox" ? { checkbox: true } : { [holds]: [group] } });
    }
    return edits.addItem(fields);
  };
  // Every column a view shows, as it shows it, for a change to one.
  const laid = (): NonNullable<View["columns"]> => {
    const said = new Map((view.columns ?? []).map((column) => [column.id, column]));
    return [...visible, ...columns.filter((column) => !visible.includes(column))].map((column) => said.get(column.id) ?? { id: column.id, visible: true });
  };
  // How a view lays its columns out is saved at once: it is moved, not tried.
  const lay = (next: View["columns"]) => {
    if (writes && !mine[saved.id]) void edits.editView("update", { ...saved, columns: next });
    change({ ...view, columns: next });
  };
  // A column's head is its name alone, as Slack's; its kind shows where it is chosen.
  const editHead = (column: Column) => {
    const one = (word: Word, run: () => void, danger = false) => (
      <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setHead(""), run())}><span>{t(word)}</span></button>
    );
    const place = visible.indexOf(column);
    const swap = (by: number) => {
      const next = laid();
      const from = next.findIndex((other) => other.id === column.id);
      const to = next.findIndex((other) => other.id === visible[place + by]?.id);
      if (from < 0 || to < 0) return;
      const [moved] = next.splice(from, 1);
      next.splice(to, 0, moved!);
      lay(next);
    };
    // Before the name, the column that tracks what is done ("작업 추적"), as Slack's.
    const done = column.is_primary_column && completed && (
      <span className="m-menu-holder m-list-done-head">
        <button type="button" aria-label={completed.name} title={completed.name} aria-expanded={head === "done"} onClick={() => setHead(head === "done" ? "" : "done")}><I.CheckCircle size={16} /></button>
        {head === "done" && (
          <>
            <div className="m-menu-catch" role="presentation" onClick={() => setHead("")} />
            <div className="m-menu m-head-menu" role="menu">
              {one("sortUp", () => change({ ...view, sorts: [{ column_id: completed.id }] }))}
              {one("sortDown", () => change({ ...view, sorts: [{ column_id: completed.id, descending: true }] }))}
              {canGroup(completed) && one("groupByField", () => change({ ...view, group_by: completed.id }))}
              {writes && <div className="m-menu-line" role="separator" />}
              {writes && one("removeTaskField", () => void edits.edit({ todo_mode: "false" }), true)}
            </div>
          </>
        )}
      </span>
    );
    return (
      <span className="m-menu-holder">
        {done}
        <button type="button" aria-expanded={head === column.id} onClick={() => setHead(head === column.id ? "" : column.id)}><span>{column.name}</span></button>
        {head === column.id && (
          <>
            <div className="m-menu-catch" role="presentation" onClick={() => setHead("")} />
            <div className="m-menu m-head-menu" role="menu">
              {writes && one("editField", () => setField(column))}
              {one("sortUp", () => change({ ...view, sorts: [{ column_id: column.id }] }))}
              {one("sortDown", () => change({ ...view, sorts: [{ column_id: column.id, descending: true }] }))}
              {!column.is_primary_column && <div className="m-menu-line" role="separator" />}
              {!column.is_primary_column && place > 1 && one("moveLeft", () => swap(-1))}
              {!column.is_primary_column && place < visible.length - 1 && one("moveRight", () => swap(1))}
              {!column.is_primary_column && one("hideField", () => lay(laid().map((other) => (other.id === column.id ? { ...other, visible: false } : other))))}
              {writes && !column.is_primary_column && !isTask(column) && one("deleteField", () => void edits.editColumn("delete", { id: column.id }), true)}
            </div>
          </>
        )}
      </span>
    );
  };
  const alone = Boolean(props.alone);
  const heads = { data, edits, alone, what, onWhat: setWhat, details, onDetails: () => setDetails(!details), onBuild: props.openWorkflow, say: props.say };
  return (
    <ListContext.Provider value={list}>
      <div className="m-list-whole">
      {alone && <ListHead {...heads} />}
      <div className="m-list-page">
        <div className="m-list-main">
          {!alone && <ListHead {...heads} />}
          <Title
            key={info.id}
            title={info.title}
            description={info.list_metadata.description}
            writes={writes}
            t={t}
            onTitle={(name) => void edits.edit({ name })}
            onDescription={(text) => void edits.edit({ description_blocks: JSON.stringify(given({ type: "text" } as Column, text)?.given.rich_text ?? []) })}
          />
          <ViewTools
            views={views}
            view={view}
            changed={Boolean(mine[saved.id])}
            columns={usable}
            visible={visible}
            onShown={(column, on) => lay(laid().map((other) => (other.id === column.id ? { ...other, visible: on } : other)))}
            tasks={tasks}
            count={order.length}
            find={find}
            onFind={setFind}
            onView={setViewID}
            onChange={change}
            onReset={drop}
            onSave={() => void edits.editView("update", view).then((went) => went && drop())}
            onEdit={edits.editView}
          />
          {view.type === "board" && by && groups ? (
            <ListBoard by={by} columns={visible} completed={completed} groups={groups} open={(one) => setOpened(one.id)} opened={opened} onAdd={add} />
          ) : view.type === "board" ? (
            <p className="m-empty">{t("boardNeedsSelect")}</p>
          ) : (
            <ListTable
              key={saved.id}
              view={view}
              columns={visible}
              completed={completed}
              items={shown}
              groups={groups}
              children={children}
              edits={edits}
              open={(one) => setOpened(one.id)}
              opened={opened}
              head={editHead}
              sorted={(view.sorts ?? []).length > 0}
              onAdd={add}
              onWidth={(column, width) => lay(laid().map((other) => (other.id === column.id ? { ...other, width } : other)))}
              addColumn={
                <span className="m-menu-holder">
                  {writes && <button type="button" aria-label={t("addField")} title={t("addField")} aria-expanded={head === "+"} onClick={() => setHead(head === "+" ? "" : "+")}><I.Plus size={16} /></button>}
                  {head === "+" && <FieldDialog t={t} anchored onClose={() => setHead("")} onSave={async (next) => (await edits.editColumn("add", next)) !== null} />}
                </span>
              }
            />
          )}
          {items.length >= info.list_limits.row_count_limit && <p className="m-menu-note">{t("listFull", { count: info.list_limits.row_count_limit })}</p>}
        </div>
        {item && (
          <ItemPane
            key={item.id}
            item={item}
            parent={items.find((one) => one.id === item.parent_record_id)}
            columns={columns}
            tasks={tasks}
            subtasks={children.get(item.id) ?? []}
            edits={edits}
            at={at}
            count={among.length}
            onStep={(by) => setOpened(among[at + by]?.id ?? opened)}
            open={(one) => setOpened(one.id)}
            onAddField={writes ? () => setField("new") : undefined}
            file={props.id}
            owner={info.access === "owner"}
            comments={comments}
            onClose={() => setOpened("")}
          />
        )}
        {!item && alone && details && <ListDetails {...heads} />}
      </div>
      </div>
      {blind.length > 0 && (
        <Confirm
          t={t}
          title={t("shareWithNamed", { names: blind.map((id) => props.names[id] ?? id).join(", ") })}
          help={t("shareWithNamedHelp")}
          yes={t("share")}
          onClose={() => setBlind([])}
          onYes={() => void act("slackLists.access.set", { list_id: info.id, access_level: "write", user_ids: blind.join(",") }).then(() => setBlind([]))}
        />
      )}
      {field && (
        <FieldDialog
          t={t}
          column={field === "new" ? undefined : field}
          onClose={() => setField(null)}
          onSave={async (next) => (await edits.editColumn(field === "new" ? "add" : "update", next)) !== null}
        />
      )}
    </ListContext.Provider>
  );
}

/** The list's title and what it is for, written in their places. */
function Title(props: { t: Words; title: string; description: string; writes: boolean; onTitle: (title: string) => void; onDescription: (text: string) => void }) {
  const { t, writes } = props;
  const [title, setTitle] = useState(props.title);
  const [description, setDescription] = useState(props.description);
  // Someone else's change comes in unless it is being written here.
  const writing = useRef("");
  useEffect(() => void (writing.current !== "title" && setTitle(props.title)), [props.title]);
  useEffect(() => void (writing.current !== "description" && setDescription(props.description)), [props.description]);
  const onEnter = (event: React.KeyboardEvent<HTMLElement>) => {
    if (event.nativeEvent.isComposing || event.key !== "Enter") return;
    event.preventDefault();
    event.currentTarget.blur();
  };
  return (
    <div className="m-list-title">
      <input
        value={title}
        readOnly={!writes}
        maxLength={255}
        aria-label={t("listName")}
        placeholder={t("untitledList")}
        onFocus={() => (writing.current = "title")}
        onChange={(event) => setTitle(event.target.value)}
        onKeyDown={onEnter}
        onBlur={() => {
          writing.current = "";
          if (title.trim() && title.trim() !== props.title) props.onTitle(title.trim());
          else setTitle(props.title);
        }}
      />
      {(writes || description) && (
        <input
          className="m-list-about"
          value={description}
          readOnly={!writes}
          aria-label={t("listAbout")}
          placeholder={t("listAbout")}
          onFocus={() => (writing.current = "description")}
          onChange={(event) => setDescription(event.target.value)}
          onKeyDown={onEnter}
          onBlur={() => {
            writing.current = "";
            if (description.trim() !== props.description) props.onDescription(description);
          }}
        />
      )}
    </div>
  );
}
