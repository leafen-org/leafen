// The to-dos tab: the list in the sidebar's place — the reader's to-dos (a
// message they set a reminder on, or words of their own) in progress and done,
// filtered by status and reminder, sorted by due or creation time, tidied in
// bulk — each row's tools (done, its reminder, cleared, its menu); the picked
// one opens on the right (TodoDetail).
import { useState, type CSSProperties, type MouseEvent, type ReactNode } from "react";

import { openNewTab } from "@leafen/shared-web/ownPlaces";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { AT, ChannelWordsOf } from "./channelMark";
import { Confirm } from "./Confirm";
import { CustomTime } from "./CustomTime";
import { useCovered } from "./hidePeople";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { MenuParts } from "./MenuParts";
import { Faces, lineText, useNamesInLines } from "./mrkdwn";
import { reminderChoices } from "./schedule";
import { openInSplit, useSplitOffered } from "./splitView";
import { Catch } from "./Under";
import type { Todo } from "./useTodos";
import { fromNow } from "./useTodos";
import type { Shown } from "./useRail";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { Submenu, SubmenuRow } from "./Submenu";
import { noted } from "./namesSaid";

export type TodoSort = "due" | "oldest" | "newest";
type Filter = { open: boolean; done: boolean; overdue: boolean; upcoming: boolean; none: boolean };
const NO_FILTER: Filter = { open: false, done: false, overdue: false, upcoming: false, none: false };

/** What the clean-up menu does to many to-dos at once. */
export type Tidy =
  | { kind: "save"; days: number | null }
  | { kind: "complete"; overdueDays: number | null }
  | { kind: "clear"; which: "all" | "open" | "done" }
  | { kind: "gone" };

function passes(todo: Todo, filter: Filter, now: number): boolean {
  if ((filter.open || filter.done) && !(filter.open && !todo.done) && !(filter.done && todo.done)) return false;
  if (!filter.overdue && !filter.upcoming && !filter.none) return true;
  const due = todo.due ? todo.due * 1000 : 0;
  return (filter.overdue && due > 0 && due < now) || (filter.upcoming && due >= now) || (filter.none && due === 0);
}

function sorted(list: Todo[], sort: TodoSort): Todo[] {
  if (sort === "oldest") return [...list].sort((a, b) => a.created - b.created);
  if (sort === "newest") return [...list].sort((a, b) => b.created - a.created);
  return [...list].sort((a, b) => (a.due ?? Infinity) - (b.due ?? Infinity) || a.created - b.created);
}

/** A check line of a menu. */
function Check({ on, label, onChange }: { on: boolean; label: string; onChange: () => void }) {
  return (
    <label className="m-check-line">
      <input type="checkbox" checked={on} onChange={onChange} />
      <span>{label}</span>
    </label>
  );
}

/** A menu line opening its own menu beside it. */
function Sub({ label, icon, children }: { label: string; icon?: ReactNode; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <SubmenuRow open={open} onOpen={() => setOpen(true)} onClose={() => setOpen(false)} row={<><span className="m-menu-label">{icon}{label}</span><I.CaretRight size={14} /></>}>
      <Submenu>{children}</Submenu>
    </SubmenuRow>
  );
}

export function TodoList(props: {
  t: Words;
  language: string;
  todos: Todo[];
  me: string;
  names: Record<string, string>;
  placeName: (channel: string) => string;
  picked?: string;
  onPick: (todo: Todo) => void;
  onAdd: () => void;
  onComplete: (todo: Todo, done: boolean) => void;
  onRemind: (todo: Todo, due: Date | null) => void;
  onRemove: (todo: Todo) => void;
  onSave: (todo: Todo) => void;
  onHome: (todo: Todo) => void;
  onTidy: (tidy: Tidy) => void;
}) {
  const { t, language } = props;
  const [filter, setFilter] = useState<Filter>(NO_FILTER);
  const [sort, setSort] = useState<TodoSort>("due");
  const [menu, setMenu] = useState<"filter" | "sort" | "tidy" | null>(null);
  // A row's menu, over everything (the list's edges don't cut it), below
  // the button that opened it or above when there is no room.
  const [rowMenu, setRowMenu] = useState<{ id: string; kind: "more" | "snooze"; place: CSSProperties } | null>(null);
  const offered = useSplitOffered();
  const openRowMenu = (event: MouseEvent<HTMLButtonElement>, todo: Todo, kind: "more" | "snooze") => {
    if (rowMenu?.id === todo.id && rowMenu.kind === kind) return setRowMenu(null);
    const button = event.currentTarget.getBoundingClientRect();
    const insetInlineEnd = window.innerWidth - sidesOf(button).end;
    const place: CSSProperties =
      window.innerHeight - button.bottom > 320 ? { position: "fixed", top: button.bottom + 4, insetInlineEnd } : { position: "fixed", bottom: window.innerHeight - button.top + 4, insetInlineEnd, top: "auto" };
    setRowMenu({ id: todo.id, kind, place });
  };
  const [custom, setCustom] = useState<Todo | null>(null);
  // A message of one the reader hid can't be found from here, nor one deleted
  // since: its row says so alone, and pressed, asks to clear it.
  const covered = useCovered(props.me);
  const [lost, setLost] = useState<{ todo: Todo; gone: boolean } | null>(null);
  const [doneOpen, setDoneOpen] = useState(true);
  const [openOpen, setOpenOpen] = useState(true);
  useNamesInLines();
  const now = Date.now();
  const shown = props.todos.filter((todo) => passes(todo, filter, now));
  const open = sorted(shown.filter((todo) => !todo.done), sort);
  // Done ones by when they were done, the latest first, unless sorted by
  // creation.
  const done = sort === "due" ? shown.filter((todo) => todo.done).sort((a, b) => (b.completed ?? 0) - (a.completed ?? 0)) : sorted(shown.filter((todo) => todo.done), sort);
  const chosen = Object.values(filter).filter(Boolean).length;
  const all = chosen === 5;
  const me = `${props.names[props.me] ?? ""}`;
  const toggle = (key: keyof Filter) => setFilter({ ...filter, [key]: !filter[key] });
  // What a clean-up would find nothing for is greyed.
  const overdueBy = (days: number) => props.todos.some((todo) => !todo.done && todo.due !== undefined && todo.due * 1000 < now - days * 86400000);
  const has = { open: props.todos.some((todo) => !todo.done), done: props.todos.some((todo) => todo.done) };
  const line = (icon: ReactNode, words: string, run: () => void, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => { setRowMenu(null); run(); }}>
      <span className="m-menu-label">{icon}{words}</span>
    </button>
  );
  const later = (todo: Todo) => (
    <>
      <div className="m-menu-group">{t("snooze")}</div>
      {reminderChoices(t, language, new Date(), true).map(([label, due]) => (
        <button key={label} type="button" role="menuitem" onClick={() => { setRowMenu(null); props.onRemind(todo, due); }}>
          <span>{label}</span>
        </button>
      ))}
      <button type="button" role="menuitem" onClick={() => { setRowMenu(null); setCustom(todo); }}>
        <span>{t("customEllipsis")}</span>
      </button>
      {todo.due && <div className="m-menu-line" role="separator" />}
      {todo.due && (
        <button type="button" role="menuitem" onClick={() => { setRowMenu(null); props.onRemind(todo, null); }}>
          <span>{t("clearReminder")}</span>
        </button>
      )}
    </>
  );
  const row = (todo: Todo) => {
    const hidden = Boolean(todo.channel && covered(todo.writer)), gone = Boolean(todo.channel && todo.gone);
    if (hidden || gone) return (
      <div key={todo.id} role="listitem" className={`m-todo m-todo-lost${props.picked === todo.id ? " m-todo-picked" : ""}`} data-leads onClick={() => setLost({ todo, gone: !hidden })}>
        <span className="m-todo-lost-mark" aria-hidden="true">{hidden ? <I.Help size={18} /> : <I.Trash size={18} />}</span>
        <span className="m-todo-words m-dim">{t(hidden ? "todoMessageLost" : "todoMessageDeleted")}</span>
      </div>
    );
    const overdue = Boolean(todo.due && todo.due * 1000 < now);
    const words = (todo.channel ? lineText(todo.text || todo.title, props.names) : todo.title).split("\n").filter((line) => line.trim()).join("\n");
    const day = new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(new Date(todo.created * 1000));
    const menuOpen = rowMenu?.id === todo.id;
    // Of a canvas or a list, whole or a day or an item in it.
    const ofCanvas = todo.file?.kind === "canvas", Mark = ofCanvas ? I.Canvas : I.ListTable, given = todo.file && todo.file.kind !== "file";
    return (
      <div
        key={todo.id}
        role="listitem"
        className={`m-todo${props.picked === todo.id ? " m-todo-picked" : ""}${menuOpen ? " m-todo-held" : ""}`}
        data-leads
        onClick={() => props.onPick(todo)}
      >
        {given ? <span className={ofCanvas ? "m-todo-list-mark m-todo-canvas-mark" : "m-todo-list-mark"} aria-hidden="true"><Mark size={20} /></span> : <Avatar name={me} size={36} />}
        <div className="m-todo-text">
          {todo.file ? (
            <button
              type="button"
              className="m-todo-words m-todo-file"
              disabled={!given}
              onClick={(event) => (event.stopPropagation(), props.onPick(todo))}
            >
              {!given && <I.Files size={16} />}
              <Faces text={words} />
            </button>
          ) : <span className="m-todo-words"><Faces text={words} /></span>}
          <span className="m-todo-facts">
            {todo.record ? (
              <span className="m-todo-item-of"><Mark size={12} /> {ofCanvas ? t("sectionInCanvas", { canvas: todo.listTitle || t("untitled") }) : t("itemInList", { list: todo.listTitle || t("untitledList") })}</span>
            ) : todo.channel ? (
              <span>{sentencePlaces({
                channel: <ChannelWordsOf id={todo.channel} said={`#${AT}`} name={props.placeName(todo.channel)} size={12} />, name: <strong>{noted(me, t("you"))}</strong>,
              }, (at) => t("ofPerson", at))}</span>
            ) : (
              <strong>{t("meMark", { name: me })}</strong>
            )}
            {given && !todo.record && <span className="m-todo-item-of"><Mark size={12} /> {t(ofCanvas ? "canvas" : "listWord")}</span>}
            {!todo.done && todo.due ? (
              <>
                <span className="m-todo-bar" aria-hidden="true" />
                {overdue ? <span className="m-overdue">{t("overdueChip", { when: fromNow(language, todo.due) })}</span> : <span>{t("dueLine", { when: fromNow(language, todo.due) })}</span>}
              </>
            ) : !todo.channel ? (
              <>
                <span className="m-todo-bar" aria-hidden="true" />
                <span>{day}</span>
              </>
            ) : null}
          </span>
        </div>
        {todo.done && <span className="m-todo-done-mark" aria-label={t("completedTodos")}><I.CheckCircle size={20} filled /></span>}
        <div className="m-todo-tools" role="toolbar" onClick={(event) => event.stopPropagation()}>
          <button type="button" className={`m-tool${todo.done ? "" : " m-tool-done"}`} aria-label={todo.done ? t("markNotDone") : t("markDone")} title={todo.done ? t("markNotDone") : t("markDone")} onClick={() => props.onComplete(todo, !todo.done)}>
            <I.CheckCircle size={18} />
          </button>
          {!todo.done && (
            <button type="button" className="m-tool" aria-label={t("editReminder")} title={t("editReminder")} onClick={(event) => openRowMenu(event, todo, "snooze")}>
              <I.Clock size={18} />
            </button>
          )}
          <button type="button" className="m-tool" aria-label={t("clearTodo")} title={t("clearTodo")} onClick={() => props.onRemove(todo)}>
            <I.Eraser size={18} />
          </button>
          <button type="button" className="m-tool" aria-label={t("moreActions")} title={t("moreActions")} onClick={(event) => openRowMenu(event, todo, "more")}>
            <I.Kebab size={18} />
          </button>
          {menuOpen && <Catch onClose={() => setRowMenu(null)} />}
          {menuOpen && rowMenu?.kind === "snooze" && (
            <div className="m-menu m-row-tools-menu" role="menu" style={rowMenu.place}>
              {later(todo)}
            </div>
          )}
          {menuOpen && rowMenu?.kind === "more" && (
            <div className="m-menu m-row-tools-menu" role="menu" style={rowMenu.place}>
              <MenuParts t={t} menu="activity" rows={{
                mark: line(<I.Check size={16} />, t(todo.done ? "markNotDone" : "markDone"), () => props.onComplete(todo, !todo.done)),
                home: todo.channel && line(<I.Home size={16} />, t("openInHome"), () => props.onHome(todo)),
                split: todo.channel && todo.ts && offered && line(<I.SidePane size={16} />, t("openInSplit"), () => openInSplit({ kind: "conversation", id: todo.channel!, at: todo.ts })),
                // Its message's own link, in a window of its own.
                "new-tab": todo.channel && todo.ts && line(<I.ArrowRight size={16} />, t("openInNewWindow"),
                  () => openNewTab(`/messenger/archives/${encodeURIComponent(todo.channel ?? "")}/p${(todo.ts ?? "").replace(".", "")}`)),
                save: todo.channel && line(<I.Bookmark size={16} />, t("moveToSavedOne"), () => props.onSave(todo)),
                remind: !todo.done && <Sub label={t("editReminder")} icon={<I.Clock size={16} />}>{later(todo)}</Sub>,
                clear: line(<I.Eraser size={16} />, t("clearTodo"), () => props.onRemove(todo), true),
              }} />
            </div>
          )}
        </div>
      </div>
    );
  };
  return (
    <div className="m-todo-list">
      <div className="m-header m-todo-head">
        <h1 className="m-title">{t("todos")}</h1>
        <div className="m-header-end">
          <button type="button" className="m-outline m-small" onClick={props.onAdd}>
            <I.CheckCircle size={16} />
            {t("addTodoButton")}
          </button>
          <button type="button" className="m-outline m-small m-tidy" aria-label={t("tidy")} aria-expanded={menu === "tidy"} onClick={() => setMenu(menu === "tidy" ? null : "tidy")}>
            <I.Broom size={16} />
            <I.Caret size={14} />
          </button>
          {menu === "tidy" && <Catch onClose={() => setMenu(null)} />}
          {menu === "tidy" && (
            <div className="m-menu m-todo-menu" role="menu">
              <div className="m-menu-group">{t("tidy")}</div>
              <Sub label={t("moveToSaved")}>
                {([3, 7, 15, null] as const).map((days) => (
                  <button key={String(days)} type="button" role="menuitem" onClick={() => { setMenu(null); props.onTidy({ kind: "save", days }); }}>
                    <span>{days ? t("lastDays", { count: days }) : t("allWord")}</span>
                  </button>
                ))}
              </Sub>
              <Sub label={t("completeTodos")}>
                {([null, 0, 30] as const).map((days) => (
                  <button key={String(days)} type="button" role="menuitem" disabled={days === null ? !has.open : !overdueBy(days)} onClick={() => { setMenu(null); props.onTidy({ kind: "complete", overdueDays: days }); }}>
                    <span>{days === null ? t("allWord") : days === 0 ? t("overdueOnly") : t("overdue30Only")}</span>
                  </button>
                ))}
              </Sub>
              <Sub label={t("clearTodos")}>
                {(["all", "open", "done"] as const).map((which) => (
                  <button key={which} type="button" role="menuitem" disabled={which === "all" ? props.todos.length === 0 : !has[which]} onClick={() => { setMenu(null); props.onTidy({ kind: "clear", which }); }}>
                    <span>{which === "all" ? t("allWord") : which === "open" ? t("openOnly") : t("completedOnly")}</span>
                  </button>
                ))}
              </Sub>
              <button type="button" role="menuitem" onClick={() => { setMenu(null); props.onTidy({ kind: "gone" }); }}>
                <span>{t("removeDeletedMessages")}</span>
              </button>
            </div>
          )}
        </div>
      </div>
      <div className="m-todo-bar-row">
        <button type="button" className="m-outline m-small" aria-label={chosen ? t("filterCount", { count: chosen }) : t("filterNone")} aria-expanded={menu === "filter"} onClick={() => setMenu(menu === "filter" ? null : "filter")}>
          <I.Filter size={16} />
          {chosen ? `(${chosen})` : t("filter")}
          <I.Caret size={14} />
        </button>
        {menu === "filter" && <Catch onClose={() => setMenu(null)} />}
        {menu === "filter" && (
          <div className="m-menu m-todo-filter" role="menu">
            <div className="m-menu-title">{t("filterBy")}</div>
            <Check on={all} label={t("selectAll")} onChange={() => setFilter(all ? NO_FILTER : { open: true, done: true, overdue: true, upcoming: true, none: true })} />
            <div className="m-menu-line" role="separator" />
            <div className="m-menu-group">{t("statusGroup")}</div>
            <Check on={filter.open} label={t("inProgress")} onChange={() => toggle("open")} />
            <Check on={filter.done} label={t("completedTodos")} onChange={() => toggle("done")} />
            <div className="m-menu-line" role="separator" />
            <div className="m-menu-group">{t("remindersGroup")}</div>
            <Check on={filter.overdue} label={t("overdueTodos")} onChange={() => toggle("overdue")} />
            <Check on={filter.upcoming} label={t("upcomingReminders")} onChange={() => toggle("upcoming")} />
            <Check on={filter.none} label={t("noReminders")} onChange={() => toggle("none")} />
          </div>
        )}
        <button type="button" className="m-outline m-small m-sort" aria-label={t("sortBy")} aria-expanded={menu === "sort"} onClick={() => setMenu(menu === "sort" ? null : "sort")}>
          <I.Sort size={16} />
          <I.Caret size={14} />
        </button>
        {menu === "sort" && <Catch onClose={() => setMenu(null)} />}
        {menu === "sort" && (
          <div className="m-menu m-todo-sort" role="menu">
            <div className="m-menu-group">{t("sortBy")}</div>
            {(["due", "oldest", "newest"] as const).map((way) => (
              <button key={way} type="button" role="menuitemradio" aria-checked={sort === way} className={sort === way ? "m-menu-on" : ""} onClick={() => { setSort(way); setMenu(null); }}>
                <span className="m-menu-label">{sort === way ? <I.Check size={16} /> : <span className="m-menu-space" />}{t(way === "due" ? "sortDue" : way === "oldest" ? "sortTodoOldest" : "sortTodoNewest")}</span>
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="m-todo-rows">
        {shown.length === 0 && chosen > 0 ? (
          <div className="m-todo-none">
            <strong>{t("nothingToShow")}</strong>
            <span>{t("filteredOut")}</span>
            <button type="button" className="m-outline m-small" onClick={() => setFilter(NO_FILTER)}>{t("clearFilters")}</button>
          </div>
        ) : (
          <>
            {(open.length > 0 || done.length === 0) && (
              <>
                <button type="button" className="m-todo-section" aria-expanded={openOpen} onClick={() => setOpenOpen(!openOpen)}>
                  {openOpen ? <I.Caret size={14} /> : <I.CaretRight size={14} />}
                  {t("inProgress")} <span className="m-tab-count">{open.length}</span>
                </button>
                {openOpen && <div role="list">{open.map(row)}</div>}
              </>
            )}
            {done.length > 0 && (
              <div className="m-todo-done-band">
                <button type="button" className="m-todo-section" aria-expanded={doneOpen} onClick={() => setDoneOpen(!doneOpen)}>
                  {doneOpen ? <I.Caret size={14} /> : <I.CaretRight size={14} />}
                  {t("completedTodos")} <span className="m-tab-count">{done.length}</span>
                </button>
                {doneOpen && <div role="list">{done.map(row)}</div>}
              </div>
            )}
          </>
        )}
      </div>
      {lost && (
        <Confirm t={t} title={t(lost.gone ? "todoGoneTitle" : "todoLostTitle")} help={t(lost.gone ? "todoGoneHelp" : "todoLostHelp")} yes={t("remove")} danger
          onClose={() => setLost(null)} onYes={() => (props.onRemove(lost.todo), setLost(null))} />
      )}
      {custom && (
        <CustomTime
          t={t}
          language={language}
          title={t("editReminder")}
          onClose={() => setCustom(null)}
          onPick={(due) => {
            props.onRemind(custom, due);
            setCustom(null);
          }}
        />
      )}
    </div>
  );
}

/** What a reminder set says for a while at the window's corner, with the way to the to-dos; or a
 * to-do's change said alone. */
export function Toast({ t, shown, onView, onClose }: { t: Words; shown: Shown; onView?: () => void; onClose: () => void }) {
  const { text, done, failed, erased, undo, again, gone, saved } = shown;
  // Taking it back closes the notice.
  const onUndo = undo && (() => (onClose(), undo()));
  // One that can be undone says its words and the way back alone.
  const mark = onUndo ? null
    : saved ? <I.Bookmark size={18} />
    : failed ? <I.Info size={16} />
    : gone ? <I.Trash size={18} />
    : erased ? <I.Eraser size={16} />
    : onView && !done ? <I.Clock size={16} />
    : <I.Check size={16} />;
  return (
    <div className={gone ? "m-toast m-toast-gone" : "m-toast"} role={failed ? "alert" : "status"}>
      {mark}
      {/* The way back goes on from the words, on their last line. */}
      <span>{text}{onView || saved ? " · " : ""}{onUndo && <> <button type="button" onClick={onUndo}>{t("undo")}</button></>}
        {again && <> <button type="button" onClick={() => (onClose(), again())}>{t("tryAgain")}</button></>}</span>
      {saved && <button type="button" onClick={() => (onClose(), broadcast({ type: "open_saved" }))}>{t("viewSaved")}</button>}
      {onView && <button type="button" onClick={onView}>{t("viewTodos")}</button>}
    </div>
  );
}
