// The line over a list, as Slack's: which view of it is shown, a search
// (🔍, opened as it is pressed), and "보기 편집" — what the view keeps out,
// sorts by, hides and groups by, its layout and whether done items show;
// each used one stands as a chip beside it. Changed here for the reader
// alone until it is saved for everyone, as Slack's.
import { useEffect, useState } from "react";

import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import { Catch, Under } from "../Under";
import type { Word } from "../words";
import { useList } from "./Cell";
import { canGroup, type Column, type View } from "./model";
import { FilterChip, GroupChip, HiddenChip, SortChip, type Chip } from "./ViewChips";

export function ViewTools(props: {
  views: View[];
  view: View;
  changed: boolean;
  columns: Column[];
  // The columns the view shows, and showing or hiding one.
  visible: Column[];
  onShown: (column: Column, shown: boolean) => void;
  tasks: boolean;
  count: number;
  find: string;
  onFind: (find: string) => void;
  onView: (id: string) => void;
  onChange: (view: View) => void;
  onSave: () => void;
  onReset: () => void;
  onEdit: (operation: string, view: Partial<View>) => Promise<View | null>;
  // A chip asked for from elsewhere (a field's "필터링"), opened each time it is asked.
  asking?: { chip: Chip; turn: number } | null;
}) {
  const list = useList();
  const { t } = list;
  const { view, columns } = props;
  const [open, setOpen] = useState<"" | "views" | "edit" | Chip>("");
  const [making, setMaking] = useState<View | "new" | null>(null);
  const [deleting, setDeleting] = useState<View | null>(null);
  const [menu, setMenu] = useState("");
  const [searching, setSearching] = useState(false);
  // The chips asked for from "보기 편집" before the view uses them.
  const [asked, setAsked] = useState<Chip[]>([]);
  const close = () => setOpen("");
  const called = (one: View) => (one.is_all_items_view ? t("allItems") : one.name);
  const used: Record<Chip, boolean> = {
    filter: (view.filters ?? []).length > 0,
    sort: (view.sorts ?? []).length > 0,
    hidden: columns.some((column) => !props.visible.includes(column) && column.type !== "todo_completed"),
    group: Boolean(view.group_by),
  };
  const chips = (["filter", "sort", "hidden", "group"] as const).filter((chip) => used[chip] || asked.includes(chip));
  // A chip closed unused goes, as Slack's.
  const openChip = (chip: Chip, on: boolean) => {
    setOpen(on ? chip : "");
    if (!on) setAsked((now) => now.filter((one) => one !== chip));
  };
  const ask = (chip: Chip) => (setAsked((now) => (now.includes(chip) ? now : [...now, chip])), setOpen(chip));
  useEffect(() => void (props.asking && ask(props.asking.chip)), [props.asking?.turn]);
  const chipProps = (chip: Chip) => ({ view, columns, visible: props.visible, open: open === chip, onOpen: (on: boolean) => openChip(chip, on), onChange: props.onChange, onShown: props.onShown });
  const editLine = (chip: Chip, word: Word, Icon: typeof I.Filter) => (
    <button type="button" role="menuitem" onClick={() => ask(chip)}><Icon size={16} /> <span>{t(word)}</span></button>
  );
  const layout = (type: View["type"]) => props.onChange({ ...view, type, ...(type === "board" && !view.group_by ? { group_by: columns.find(canGroup)?.id } : {}) });
  return (
    <div className="m-list-tools">
      <span className="m-menu-holder">
        <button type="button" className="m-view-pick" aria-expanded={open === "views"} onClick={() => setOpen(open === "views" ? "" : "views")}>
          <I.Folder size={16} /> <strong>{called(view)}</strong> <I.Caret size={12} />
        </button>
        {open === "views" && (
          <>
            <div className="m-menu-catch" role="presentation" onClick={() => (close(), setMenu(""))} />
            <div className="m-menu m-views" role="menu">
              <div className="m-menu-group">{t("viewsWord")}</div>
              {props.views.map((one) => (
                <span key={one.id} className="m-view-row">
                  <button type="button" role="menuitemradio" aria-checked={one.id === view.id} onClick={() => (close(), props.onView(one.id))}>
                    {one.type === "board" ? <I.Board size={16} /> : <I.ListTable size={16} />}
                    <span>{called(one)}</span>
                    {one.id === view.id && <small>{t("itemCount", { count: props.count })}</small>}
                    {one.id === view.id && <I.Check size={14} />}
                  </button>
                  {list.writes && !one.is_all_items_view && (
                    <span className="m-menu-holder">
                      <button type="button" className="m-icon-button" aria-label={t("viewMenu")} aria-expanded={menu === one.id} onClick={() => setMenu(menu === one.id ? "" : one.id)}><I.Kebab size={16} /></button>
                      {menu === one.id && <Catch onClose={() => setMenu("")} />}
                      {menu === one.id && (
                        <div className="m-menu m-view-own" role="menu">
                          <button type="button" role="menuitem" onClick={() => (close(), setMenu(""), setMaking(one))}><span>{t("editView")}</span></button>
                          <button type="button" role="menuitem" className="m-danger" onClick={() => (close(), setMenu(""), setDeleting(one))}><span>{t("deleteView")}</span></button>
                        </div>
                      )}
                    </span>
                  )}
                </span>
              ))}
              {list.writes && <div className="m-menu-line" role="separator" />}
              {list.writes && <button type="button" role="menuitem" onClick={() => (close(), setMaking("new"))}><I.Plus size={16} /> <span>{t("newView")}</span></button>}
            </div>
          </>
        )}
      </span>
      <span className="m-list-tools-line" role="separator" />
      {searching || props.find ? (
        <label className="m-dms-find m-list-find">
          <I.Search size={14} />
          <input
            autoFocus
            value={props.find}
            placeholder={t("typeToSearch")}
            aria-label={t("search")}
            onChange={(event) => props.onFind(event.target.value)}
            onBlur={() => props.find || setSearching(false)}
            onKeyDown={(event) => event.key === "Escape" && !props.find && setSearching(false)}
          />
          <button type="button" className="m-icon-button" aria-label={t("clearValue")} onClick={() => (props.onFind(""), setSearching(false))}><I.Close size={12} /></button>
        </label>
      ) : (
        <button type="button" className="m-list-tool" aria-label={t("search")} title={t("search")} onClick={() => setSearching(true)}><I.Search size={16} /></button>
      )}
      <span className="m-menu-holder">
        <button type="button" className="m-list-tool" aria-label={t("editView")} title={t("editView")} aria-expanded={open === "edit"} onClick={() => setOpen(open === "edit" ? "" : "edit")}><I.Sliders size={16} /></button>
        {open === "edit" && (
          <Under label={t("editView")} onClose={close}>
            <div className="m-list-edit-view">
              <div className="m-dialog-head">
                <h2>{t("editView")}</h2>
                <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={16} /></button>
              </div>
              {editLine("filter", "filtering", I.Filter)}
              {editLine("sort", "sortWord", I.Sort)}
              {editLine("hidden", "hideField", I.EyeOff)}
              {editLine("group", "groupByWord", I.Board)}
              <div className="m-menu-line" role="separator" />
              <strong className="m-list-edit-label">{t("layoutWord")}</strong>
              <div className="m-view-layouts" role="radiogroup" aria-label={t("layoutWord")}>
                {(["table", "board"] as const).map((one) => (
                  <button key={one} type="button" role="radio" aria-checked={view.type === one} onClick={() => layout(one)}>
                    {one === "table" ? <I.ListTable size={20} /> : <I.Board size={20} />} {t(one === "table" ? "layoutTable" : "layoutBoard")}
                  </button>
                ))}
              </div>
              {props.tasks && (
                <label className="m-switch m-list-edit-switch">
                  <span>{t("showCompleted")}</span>
                  <input type="checkbox" role="switch" checked={view.show_completed_items} onChange={(event) => props.onChange({ ...view, show_completed_items: event.target.checked })} />
                </label>
              )}
            </div>
          </Under>
        )}
      </span>
      {chips.includes("filter") && <FilterChip {...chipProps("filter")} />}
      {chips.includes("sort") && <SortChip {...chipProps("sort")} />}
      {chips.includes("hidden") && <HiddenChip {...chipProps("hidden")} />}
      {chips.includes("group") && <GroupChip {...chipProps("group")} />}
      <span className="m-viewer-gap" />
      {props.changed && (
        <span className="m-view-changed">
          <button type="button" className="m-plain m-small" onClick={props.onReset}>{t("resetView")}</button>
          {list.writes && <button type="button" className="m-green m-small" onClick={props.onSave}>{t("saveView")}</button>}
        </span>
      )}
      {making && (
        <ViewDialog
          view={making === "new" ? undefined : making}
          columns={columns}
          onClose={() => setMaking(null)}
          onSave={async (next) => {
            const made = await props.onEdit(making === "new" ? "add" : "update", making === "new" ? next : { ...making, ...next });
            if (made) (setMaking(null), props.onView(made.id));
          }}
        />
      )}
      {deleting && <Confirm
        t={t}
        title={t("deleteViewConfirm", { name: deleting.name })}
        help={t("deleteViewHelp")}
        yes={t("delete")}
        danger
        onClose={() => setDeleting(null)}
        onYes={() => (setDeleting(null), void props.onEdit("delete", { id: deleting.id }))}
      />}
    </div>
  );
}

/** "새 보기": its name, whether it is a table or a board, and what it is grouped by. */
function ViewDialog(props: { view?: View; columns: Column[]; onClose: () => void; onSave: (view: Partial<View>) => Promise<void> }) {
  const { t } = useList();
  const [name, setName] = useState(props.view?.name ?? "");
  const [type, setType] = useState<"table" | "board">(props.view?.type ?? "table");
  const [by, setBy] = useState(props.view?.group_by ?? "");
  const [going, setGoing] = useState(false);
  const groups = props.columns.filter(canGroup);
  const title = t(props.view ? "editView" : "newView");
  const ready = name.trim() !== "" && (type === "table" || by !== "");
  const save = () => {
    if (!ready) return;
    setGoing(true);
    void props.onSave({ name: name.trim(), type, group_by: by || undefined, ...(props.view ? {} : { show_completed_items: true }) }).finally(() => setGoing(false));
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-field-dialog" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("newViewHelp")}</p>
        <label className="m-field-name">
          {t("viewName")}
          <input autoFocus maxLength={60} value={name} onChange={(event) => setName(event.target.value)} onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && save()} />
        </label>
        <div className="m-view-layouts" role="radiogroup" aria-label={t("layoutWord")}>
          {(["table", "board"] as const).map((one) => (
            <button key={one} type="button" role="radio" aria-checked={type === one} onClick={() => setType(one)}>{one === "table" ? <I.ListTable size={20} /> : <I.Board size={20} />} {t(one === "table" ? "layoutTable" : "layoutBoard")}</button>
          ))}
        </div>
        <label className="m-field-name">
          {t("groupByWord")}
          <select value={by} onChange={(event) => setBy(event.target.value)}>
            <option value="">{t("pickOption")}</option>
            {groups.map((column) => <option key={column.id} value={column.id}>{column.name}</option>)}
          </select>
        </label>
        {type === "board" && groups.length === 0 && <p className="m-menu-note">{t("boardNeedsSelect")}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!ready || going} onClick={save}>{t(props.view ? "save" : "create")}</button>
        </div>
      </div>
    </Over>
  );
}
