// A list on the screen: its title and what it is for, its views, the items of
// the one shown as a table or a board, and an item opened at its right. Loaded
// apart from the messenger's screens, as it is opened.
import { useEffect, useMemo, useRef, useState } from "react";

import "./list.css";
import "./board.css";
import "./listTools.css";
import "./views.css";
import { copyText } from "@leafen/shared-web/copyText";

import { AskAccess } from "../AskAccess";
import { ReadFailed } from "../FailedLine";
import { useComments } from "../Comments";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { TemplateFrame } from "../TemplateHead";
import { useGivenTitle } from "../useTabTitle";
import { uncover, useOwnSide } from "../sidePane";
import { Under } from "../Under";
import type { Words } from "../words";
import { GivenShare } from "../GivenShare";
import { narrow } from "../phone";
import { sayDone } from "../act";
import { given, ListContext, type ListContextValue } from "./Cell";
import { useListUndo } from "./listUndo";
import { FieldDialog } from "./FieldDialog";
import { canTell, tells } from "./fieldKinds";
import { FieldLines, type FieldActions } from "./FieldMenu";
import { ItemHistory } from "./ItemHistory";
import { ItemPane } from "./ItemPane";
import { ListBoard } from "./ListBoard";
import { ListArchived } from "./ListArchived";
import { ListDetails, ListHead } from "./ListHead";
import type { ListWhat } from "./ListMenu";
import { ListTitle } from "./ListTitle";
import { ListTable } from "./ListTable";
import { AddRound, ListStart, unwritten } from "./ListStart";
import { startListWorkflow } from "./ListWorkflows";
import { takeAskedView, useDefaultViews, usePinnedViews } from "./defaultView";
import { builtInViews, HOLDS, canGroup, columnsOf, groupsOf, isTask, operatorsOf, primaryOf, shownOf, worded, type Choice, type Column, type Item, type View } from "./model";
import { ShareNamed } from "./ShareNamed";
import { useLacking } from "./lacking";
import { NOBODY, useListData, type CellValue, type ListEdits } from "./useListData";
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
  // Its link, and the workspace everyone with it is of.
  link: string;
  workspace: string;
  say: (text: string) => void;
  onGone: () => void;
  // On a page of its own, not a conversation's tab.
  alone?: boolean;
  // In a split view beside what was open, what closes it.
  onClose?: () => void;
  // Standing in a canvas: its items alone, its name the canvas's to say (onTitle).
  embedded?: boolean;
  onTitle?: (title: string) => void;
};

export default function ListPane(props: ListProps) {
  const { t } = props;
  const { data, why, again, blind, setBlind, ...changes } = useListData(props.id, props.onGone);
  const [viewID, setViewID] = useState("");
  // A view as the reader changed it, for them alone until it is saved.
  const [mine, setMine] = useState<Record<string, View>>({});
  const [find, setFind] = useState("");
  const [opened, setOpened] = useState(props.item ?? "");
  // A field's window: one to change, a new one, or one to put beside another ("필드 삽입").
  const [field, setField] = useState<Column | { beside: Column; right: boolean } | null>(null);
  // A chip the reader asked for from a field's menu ("필터링"), each time anew.
  const [asking, setAsking] = useState<{ chip: "filter"; turn: number } | null>(null);
  const [head, setHead] = useState("");
  const [what, setWhat] = useState<ListWhat>("");
  const [details, setDetails] = useState(false);
  // An item put away, opened from the list turned to those (ListArchived.tsx).
  const [kept, setKept] = useState<Item | null>(null);
  // The item being shared, and the one whose history is at the right.
  const [sharing, setSharing] = useState("");
  const [history, setHistory] = useState("");
  // The templates offered under a list nothing is written in, put away; the
  // item the round "+" makes, until its window opens on its name.
  const [startShut, setStartShut] = useState(false);
  const [naming, setNaming] = useState<{ id: string } | null>(null);
  const toFirst = useRef(() => {});
  const named = useMemo(() => ({ users: props.names, channels: props.channelName, me: props.me }), [props.names, props.channelName, props.me]);

  const info = data?.info;
  const comments = useComments(props.id);
  useGivenTitle(props.alone && info ? info.title || t("untitledList") : undefined);
  useEffect(() => void (info && props.onTitle?.(info.title)), [info?.title]);
  // The columns a list begins with read in the reader's language until
  // someone names them.
  const columns = useMemo(() => {
    return (info?.list_metadata.schema ?? []).map((column) => worded(t, column));
  }, [info?.list_metadata.schema, t]);
  const tasks = info?.list_metadata.todo_mode ?? false;
  const views = useMemo(() => [...(info?.list_metadata.views ?? []), ...builtInViews(t, columns, tasks)], [info?.list_metadata.views, columns, tasks, t]);
  // It opens on the reader's default view, else the list's (defaultView.ts).
  const defaults = useDefaultViews(props.id, views);
  const pinned = usePinnedViews(props.id);
  // The one a link to it names, now or as it opens.
  useEffect(() => setViewID((now) => takeAskedView(props.id) || now), [props.id]);
  useLive((event) => {
    if (event.type === "show_list_view" && event.list === props.id) setViewID(takeAskedView(props.id) || String(event.view));
  });
  const saved = views.find((one) => one.id === viewID) ?? defaults.opening;
  const view = saved && (mine[saved.id] ?? saved);
  const items = data?.items ?? [];
  const shown = useMemo(() => (view ? shownOf(view, items, columns, named, find) : []), [view, items, columns, named, find]);
  const children = useMemo(() => {
    const under = new Map<string, Item[]>();
    for (const item of items) if (item.parent_record_id) under.set(item.parent_record_id, [...(under.get(item.parent_record_id) ?? []), item]);
    return under;
  }, [items]);
  const by = columns.find((column) => column.id === view?.group_by && canGroup(column)) ?? (view?.type === "board" ? columns.find(canGroup) : undefined);
  // A rating's groups stand most first where the view sorts it so.
  const most = Boolean(view?.sorts?.some((sort) => sort.column_id === by?.id && sort.descending));
  const groups = useMemo(() => (by ? groupsOf(by, shown, named, t(HOLDS[by.type] === "checkbox" ? "uncheckedWord" : "noneOfIt", { name: by.name }), t("checkedWord"), most) : null), [by, shown, named, most]);
  const writes = Boolean(info && info.access !== "read");
  // What the reader changes in its items can be taken back (⌘Z).
  const undoing = useListUndo({ t, me: props.me, items, columns, edits: changes, say: props.say });
  const edits: ListEdits = { ...changes, ...undoing };

  const lacking = useLacking(props.id);
  const list = useMemo<ListContextValue>(
    () => ({
      id: props.id,
      t,
      language: props.language,
      me: props.me,
      named,
      channels: props.channels,
      writes,
      lacking,
      asking: blind.people.length > 0,
      link: props.link,
      workspace: props.workspace,
      say: props.say,
      openPerson: props.openPerson,
      openChannel: props.openChannel,
      openAddress: props.openAddress,
      openCanvas: props.openCanvas,
      save: (item, column, given, shown) => undoing.setCells([{ item, column, given, shown }]),
      saveCells: undoing.setCells,
      takeBack: undoing.takeBack,
      addChoice: async (column, label): Promise<Choice | null> => {
        const colors = ["red", "orange", "yellow", "green", "cyan", "blue", "purple", "pink"];
        const choices = column.options?.choices ?? [];
        const made = await edits.editColumn("update", { ...column, options: { ...column.options, choices: [...choices, { value: "", label, color: colors[choices.length % colors.length] }] } });
        return made?.options?.choices?.find((choice) => choice.label === label) ?? null;
      },
      shareItem: (item) => setSharing(item.id),
      historyOf: (item) => (props.embedded ? broadcast({ type: "open_list", file: props.id, item: item.id }) : (setOpened(""), setHistory(item.id))),
    }),
    [t, props.language, props.me, named, props.channels, writes, props.id, lacking, blind],
  );
  // A list opens with the keys on it: at its name's end while nothing is
  // written in it, else on its first item; one a template just filled, too.
  const blank = Boolean(info && writes && !props.embedded && unwritten(t, info, items));
  // An item, its history or the list's details at its end, one of them, under a profile opened from it.
  const alone = Boolean(props.alone || props.onClose);
  const beside = history ? `history:${history}` : opened || naming ? `item:${opened}` : alone && details ? "details" : "";
  const show = (about: boolean) => (setHistory(""), setNaming(null), setOpened(""), setDetails(about));
  const seen = useOwnSide(props.embedded || props.onClose ? "" : beside, () => show(false)) || Boolean(props.onClose);
  const about = seen && beside === "details";
  const place = useRef<HTMLDivElement>(null);
  const came = useRef("");
  useEffect(() => {
    if (!info || props.embedded || props.item || came.current === info.id) return;
    came.current = info.id;
    const at = document.activeElement;
    // Not from a box being written in elsewhere, nor over a phone's keyboard.
    if (narrow() || (at?.matches("input, textarea, [contenteditable]") && !place.current?.contains(at))) return;
    const name = place.current?.querySelector<HTMLInputElement>(".m-list-title input");
    if (blank && name) (name.focus({ preventScroll: true }), name.setSelectionRange(name.value.length, name.value.length));
    else toFirst.current();
  }, [info]);
  // The item asked for opens once the list is read.
  useEffect(() => setOpened(props.item ?? ""), [props.item, props.id]);

  const around = props.embedded ? undefined : "m-canvas";
  if (!data && why)
    return <div className={around}>{why === "list_not_found" ? <AskAccess t={t} file={props.id} shut={t("listNotFound")} onOpen={again} /> : <ReadFailed t={t} why={why} words={t("listFailed")} onRetry={again} />}</div>;
  if (!data || !info || !saved || !view) return <div className={around} aria-busy="true"><div className="m-older" /></div>;

  const visible = columnsOf(view, columns, tasks);
  const usable = columns.filter((column) => tasks || !isTask(column));
  const completed = tasks ? columns.find((column) => column.type === "todo_completed") : undefined;
  const change = (next: View) => setMine((now) => ({ ...now, [saved.id]: next }));
  const drop = () => setMine(({ [saved.id]: _gone, ...rest }) => rest);
  const order = groups ? groups.flatMap((group) => group.items) : shown;
  const item = items.find((one) => one.id === opened) ?? (kept?.id === opened ? kept : undefined);
  const among = item === kept && kept ? [kept] : item?.parent_record_id ? (children.get(item.parent_record_id) ?? []) : order;
  const at = among.findIndex((one) => one.id === opened);
  // A new item takes what its group says, so it stands where it was added.
  const add = (group: string, name?: string, after?: string) => {
    const fields: { column: Column; given: CellValue }[] = [];
    const titled = name ? given(primaryOf(columns), name) : null;
    if (titled) fields.push({ column: primaryOf(columns), given: titled.given });
    if (by && group) {
      const holds = HOLDS[by.type]!;
      fields.push({ column: by, given: holds === "checkbox" ? { checkbox: true } : { [holds]: [holds === "rating" ? Number(group) : group] } });
    }
    return edits.addItem(fields, { after });
  };
  // Every column a view shows, as it shows it, for a change to one.
  const laid = (): NonNullable<View["columns"]> => {
    const said = new Map((view.columns ?? []).map((column) => [column.id, column]));
    return [...visible, ...columns.filter((column) => !visible.includes(column))].map((column) => said.get(column.id) ?? { id: column.id, visible: true });
  };
  // How a view lays its columns out is saved at once: it is moved, not tried.
  const lay = (next: View["columns"]) => keep({ ...view, columns: next });
  // Saved as it is, for everyone, unless the reader has changed the view for
  // themselves meanwhile: then it waits with their changes.
  const keep = (next: View) => {
    const saving = writes && !mine[saved.id] && !saved.built_in;
    change(next);
    if (saving) void edits.editView("update", next).then((went) => went && drop());
  };
  // A column's head is its name alone; its kind shows where it is chosen.
  // Pressed, it has the field's lines as an item's "필드 옵션" has them
  // (FieldMenu.tsx), and one that can go is deleted from there too.
  const editHead = (column: Column) => {
    const menu = (of: Column, open: string, extra?: Partial<FieldActions>) => head === open && (
      <Under label={of.name} className="m-head-menu m-field-menu" role="menu" onClose={() => setHead("")}>
        <FieldLines column={of} fields={{ ...fields, ...extra }} run={(then) => (setHead(""), then())} />
      </Under>
    );
    // Before the name, the column that tracks what is done ("작업 추적").
    const done = column.is_primary_column && completed && (
      <span className="m-menu-holder m-list-done-head">
        <button type="button" aria-label={completed.name} title={completed.name} aria-expanded={head === "done"} onClick={() => setHead(head === "done" ? "" : "done")}><I.CheckCircle size={16} /></button>
        {menu(completed, "done")}
      </span>
    );
    const remove = writes && !column.is_primary_column && !isTask(column) ? () => void edits.editColumn("delete", { id: column.id }) : undefined;
    return (
      <span className="m-menu-holder">
        {done}
        <button type="button" className={column.is_primary_column ? "m-list-head-name" : undefined} aria-expanded={head === column.id} onClick={() => setHead(head === column.id ? "" : column.id)}><span>{column.name}</span>
          {/* Whether the people put in it are told, by the 🔔 after its name; an assignee's always, and says nothing of it. */}
          {canTell(column) && column.options?.notify_users !== undefined && (tells(column)
            ? <span className="m-list-bell" title={t("notifyNamedHelp")}><I.Bell size={14} label={t("notifyNamed")} /></span>
            : <span className="m-list-bell" title={t("notifyNamedOff")}><I.BellOff size={14} /></span>)}</button>
        {menu(column, column.id, { remove })}
        {/* Edited from its menu, under its head ("필드 편집"). */}
        {field && !("beside" in field) && field.id === column.id && (
          <FieldDialog t={t} column={field} onClose={() => setField(null)} onSave={async (next) => (await edits.editColumn("update", next)) !== null}
            onConvert={convert} onAdd={(next) => insert(next, column, true)} />
        )}
        {/* One put beside it ("필드 삽입"), made under its head too. */}
        {field && "beside" in field && field.beside.id === column.id && (
          <FieldDialog t={t} onClose={() => setField(null)} onSave={(next) => insert(next, field.beside, field.right)} />
        )}
      </span>
    );
  };
  // A field dragged by its head onto another's stands there: before it, dragged
  // leftwards, after it, rightwards; never before the primary field.
  const move = (column: Column, onto: Column) => {
    const next = laid();
    const from = next.findIndex((other) => other.id === column.id);
    const to = next.findIndex((other) => other.id === onto.id);
    if (from < 0 || to < 0 || from === to) return;
    const [moved] = next.splice(from, 1);
    next.splice(Math.max(next.findIndex((other) => other.id === onto.id) + (from < to ? 1 : 0), 1), 0, moved!);
    lay(next);
  };
  const openItem = (one: Item) => (props.embedded ? broadcast({ type: "open_list", file: info.id, item: one.id }) : (uncover(), setHistory(""), setOpened(one.id)));
  // A new field put beside another, as the view lays its fields out.
  const insert = async (next: Partial<Column>, beside: Column, right: boolean) => {
    const made = await edits.editColumn("add", next);
    if (made) {
      const order = laid().filter((one) => one.id !== made.id);
      order.splice(order.findIndex((one) => one.id === beside.id) + (right ? 1 : 0), 0, { id: made.id, visible: true });
      lay(order);
    }
    return made !== null;
  };
  // A field given another kind, said with the way back.
  const convert = async (column: Partial<Column>) => {
    const version = await edits.convertColumn(column);
    if (version !== null) sayDone(t("fieldConverted"), () => void edits.putColumnBack(column.id!, version));
    return version !== null;
  };
  // A field's "필드 옵션" at an item's menu.
  const fields: FieldActions = {
    edit: writes ? setField : undefined,
    sort: (column, descending) => change({ ...view, sorts: [{ column_id: column.id, ...(descending ? { descending } : {}) }] }),
    frozen: Boolean(view.stick_column_left),
    freeze: (on) => keep({ ...view, stick_column_left: on }),
    wrapped: (column) => Boolean(view.columns?.find((one) => one.id === column.id)?.should_wrap_text),
    wrap: (column, on) => lay(laid().map((other) => (other.id === column.id ? { ...other, should_wrap_text: on } : other))),
    hide: (column) => lay(laid().map((other) => (other.id === column.id ? { ...other, visible: false } : other))),
    canGroup,
    group: (column) => change({ ...view, group_by: column.id }),
    insert: writes ? (column, right) => setField({ beside: column, right }) : undefined,
    filter: (column) => {
      change({ ...view, filters: [...(view.filters ?? []), { column_id: column.id, operator: operatorsOf(column)[0]!, values: [] }] });
      setAsking({ chip: "filter", turn: Date.now() });
    },
    removeTasks: writes && tasks ? () => void edits.edit({ todo_mode: "false" }) : undefined,
    tell: writes ? (column, on) => void edits.editColumn("update", { ...column, options: { ...column.options, notify_users: on } }) : undefined,
    notify: (column, where) => {
      if (where === "manage") return setWhat("workflows");
      const made = { list: info.id, title: info.title || t("untitledList"), name: primaryOf(columns), me: props.me, column: column.id };
      void startListWorkflow(t, where === "channel" ? "channel" : "notify", made).then((id) => id && props.openWorkflow(id));
    },
  };
  // The items of the view, as a table or a board.
  const body = view.type === "board" && by && groups ? (
    <ListBoard by={by} columns={visible} completed={completed} groups={groups} open={openItem} opened={opened} onAdd={add} />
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
      open={openItem}
      opened={opened}
      head={editHead}
      sorted={(view.sorts ?? []).length > 0}
      fields={fields}
      onMove={move}
      onAdd={add}
      toFirst={toFirst}
      onWidth={(column, width) => lay(laid().map((other) => (other.id === column.id ? { ...other, width } : other)))}
      addColumn={
        <span className="m-menu-holder">
          {writes && <button type="button" aria-label={t("addField")} title={t("addField")} aria-expanded={head === "+"} onClick={() => setHead(head === "+" ? "" : "+")}><I.Plus size={16} /></button>}
          {head === "+" && <FieldDialog t={t} toEnd onClose={() => setHead("")} onSave={async (next) => (await edits.editColumn("add", next)) !== null} />}
        </span>
      }
    />
  );
  // An item shared, and those one names in it who can't see the list yet.
  const windows = (
    <>
      {sharing && (
        <GivenShare
          {...{ t, me: props.me, link: props.link, workspace: props.workspace, say: props.say }}
          kind="list"
          item={sharing}
          names={props.names}
          channelName={props.channelName}
          info={{ id: info.id, title: info.title, owner: info.user ?? "", ...data.sharing }}
          onClose={() => setSharing("")}
        />
      )}
      {blind.people.length > 0 && <ShareNamed blind={blind} data={data} onClose={() => setBlind(NOBODY)} />}
    </>
  );
  // In a canvas, that alone: an item opens on the list's own page.
  if (props.embedded) return <ListContext.Provider value={list}>{body}{windows}</ListContext.Provider>;
  const heads = { data, edits, alone, what, onWhat: setWhat, details: about, onDetails: () => (uncover(), show(!about)), onBuild: props.openWorkflow, say: props.say, onClose: props.onClose };
  return (
    <ListContext.Provider value={list}>
      <div className="m-list-whole" data-view-page="">
      {alone && <ListHead {...heads} />}
      <div className="m-list-page">
        <TemplateFrame t={t} kind="list" on={alone && !props.onClose && writes && info.list_metadata.is_template}>
        <div className="m-list-main" ref={place}>
          {!alone && <ListHead {...heads} />}
          {what === "archived" ? (
            <ListArchived id={info.id} title={info.title} columns={visible} view={view} edits={edits}
              onOpen={(one) => (setKept(one), setOpened(one.id))} onBack={() => setWhat("")} />
          ) : (<>
          <ListTitle
            key={info.id}
            title={info.title}
            description={info.list_metadata.description}
            writes={writes}
            t={t}
            onNext={() => toFirst.current()}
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
            countOf={(one) => shownOf(mine[one.id] ?? one, items, columns, named).length}
            onArchive={(one) => void edits.archive(shownOf(mine[one.id] ?? one, items, columns, named).map(({ id }) => id), true)}
            title={info.title || t("untitledList")}
            find={find}
            onFind={setFind}
            onView={setViewID}
            onChange={change}
            onReset={drop}
            onSave={() => void edits.editView("update", view).then((went) => went && drop())}
            onEdit={edits.editView}
            defaults={defaults}
            onDefault={(one, others) => {
              // Set, it is the view shown.
              setViewID(one.id);
              void (others ? edits.editView("default", { id: one.id }) : defaults.set(one.id));
            }}
            pinned={pinned}
            onCopyLink={(one) => void copyText(`${props.link}?view_id=${encodeURIComponent(one.id)}`).then((copied) => copied && props.say(t("linkCopied")))}
            asking={asking}
          />
          {body}
          {blank ? <ListStart shut={startShut} onShut={setStartShut} onFilled={() => (came.current = "")} /> : null}
          {writes && (!blank || startShut) && <AddRound onAdd={() => {
            // Its window shows at once, and takes its name once it is made.
            (setHistory(""), setOpened(""), setNaming({ id: "" }));
            void add("").then((id) => (setNaming((now) => now && (id ? { id } : null)), id && setOpened(id)));
          }} />}
          {items.length >= info.list_limits.row_count_limit && <p className="m-menu-note">{t("listFull", { count: info.list_limits.row_count_limit })}</p>}
          </>)}
        </div>
        </TemplateFrame>
        <div className="m-own-side" hidden={!seen}>
        {history && items.some((one) => one.id === history) ? (
          <ItemHistory key={history} item={items.find((one) => one.id === history)!} columns={columns} onClose={() => setHistory("")} />
        ) : item && (
          <ItemPane
            key={item.id}
            item={item}
            naming={naming?.id === item.id}
            parent={items.find((one) => one.id === item.parent_record_id)}
            columns={columns}
            tasks={tasks}
            subtasks={children.get(item.id) ?? []}
            edits={edits}
            at={at}
            count={among.length}
            onStep={(by) => (setNaming(null), setOpened(among[at + by]?.id ?? opened))}
            open={openItem}
            onAddField={writes ? async (next) => (await edits.editColumn("add", next)) !== null : undefined}
            file={props.id}
            owner={info.access === "owner"}
            comments={comments}
            onClose={() => (setNaming(null), setOpened(""))}
          />
        )}
        {naming && !item && !history && <aside className="m-item-pane" aria-label={t("itemWord")} aria-busy="true"><div className="m-dialog-head"><h2>{t("itemWord")}</h2></div></aside>}
        {!item && !history && !naming && alone && details && <ListDetails {...heads} />}
        </div>
      </div>
      </div>
      {windows}
    </ListContext.Provider>
  );
}
