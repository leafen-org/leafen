// The line over a list: which view of it is shown, a search (🔍, opened as it
// is pressed), and "보기 편집" — what the view keeps out, sorts by, hides and
// groups by, its layout and whether done items show; each used one stands as a
// chip beside it. Changed here for the reader alone until it is saved for
// everyone. The views themselves are ViewsMenu.tsx; one's items put away at
// once ("보기에서 항목 보관") are asked about first.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState } from "react";

import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import { Under } from "../Under";
import { asName, type Word } from "../words";
import { useList } from "./Cell";
import { canGroup, type Column, type View } from "./model";
import { FilterChip, GroupChip, HiddenChip, SortChip, type Chip } from "./ViewChips";
import type { Defaults } from "./defaultView";
import { ViewRename, ViewsMenu } from "./ViewsMenu";

export function ViewTools(props: {
  views: View[];
  view: View;
  changed: boolean;
  columns: Column[];
  // The columns the view shows, and showing or hiding one.
  visible: Column[];
  onShown: (column: Column, shown: boolean) => void;
  tasks: boolean;
  // How many items a view shows, and putting those away.
  countOf: (view: View) => number;
  onArchive: (view: View) => void;
  title: string;
  find: string;
  onFind: (find: string) => void;
  onView: (id: string) => void;
  onChange: (view: View) => void;
  onSave: () => void;
  onReset: () => void;
  onEdit: (operation: string, view: Partial<View>) => Promise<View | null>;
  // The views it opens on: the reader's own ("" none) and the list's, marked
  // "내 기본 보기" and "기본값"; set from a view's ⋮.
  defaults: Defaults;
  onDefault: (view: View, others: boolean) => void;
  pinned: { pinned: string[]; pin: (view: string, on: boolean) => Promise<boolean> };
  onCopyLink: (view: View) => void;
  // A chip asked for from elsewhere (a field's "필터링"), opened each time it is asked.
  asking?: { chip: Chip; turn: number } | null;
}) {
  const list = useList();
  const { t } = list;
  const { view, columns } = props;
  const [open, setOpen] = useState<"" | "views" | "edit" | Chip>("");
  const [making, setMaking] = useState(false);
  const [renaming, setRenaming] = useState<View | null>(null);
  const [archiving, setArchiving] = useState<View | null>(null);
  const [deleting, setDeleting] = useState<View | null>(null);
  const [searching, setSearching] = useState(false);
  // The chips asked for from "보기 편집" before the view uses them.
  const [asked, setAsked] = useState<Chip[]>([]);
  const close = () => setOpen("");
  const called = (one: View) => (one.is_all_items_view ? t("allItems") : one.name);
  // The copy is made and shown.
  const duplicate = async ({ id: _own, is_default_view: _default, name, ...one }: View) => {
    const made = await props.onEdit("add", { ...one, name: asName(t("copyOf", { name })).slice(0, 60) });
    if (made) props.onView(made.id);
  };
  const used: Record<Chip, boolean> = {
    filter: (view.filters ?? []).length > 0,
    sort: (view.sorts ?? []).length > 0,
    hidden: columns.some((column) => !props.visible.includes(column) && column.type !== "todo_completed"),
    group: Boolean(view.group_by),
  };
  const chips = (["group", "sort", "filter", "hidden"] as const).filter((chip) => used[chip] || asked.includes(chip));
  // A chip closed unused goes.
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
          <ViewsMenu views={props.views} view={view} count={props.countOf} defaults={props.defaults} pinned={props.pinned.pinned} onView={props.onView}
            onNew={list.writes ? () => setMaking(true) : undefined} onClose={close}
            acts={{
              rename: setRenaming, makeDefault: props.onDefault, pin: (one, on) => void props.pinned.pin(one.id, on), copyLink: props.onCopyLink,
              duplicate: (one) => void duplicate(one), archive: setArchiving, remove: setDeleting,
            }} />
        )}
        {renaming && <ViewRename view={renaming} onClose={() => setRenaming(null)} onSave={(name) => void props.onEdit("update", { ...renaming, name })} />}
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
      {chips.includes("group") && <GroupChip {...chipProps("group")} />}
      {chips.includes("sort") && <SortChip {...chipProps("sort")} />}
      {chips.includes("filter") && <FilterChip {...chipProps("filter")} />}
      {chips.includes("hidden") && <HiddenChip {...chipProps("hidden")} />}
      <span className="m-viewer-gap" />
      {props.changed && (
        <span className="m-view-changed">
          <button type="button" className="m-plain m-small" onClick={props.onReset}>{t("resetView")}</button>
          {list.writes && !view.built_in && <button type="button" className="m-green m-small" onClick={props.onSave}>{t("saveView")}</button>}
        </span>
      )}
      {making && (
        <ViewDialog
          columns={columns}
          onClose={() => setMaking(false)}
          onSave={async (next) => {
            const made = await props.onEdit("add", next);
            if (made) (setMaking(false), props.onView(made.id));
          }}
        />
      )}
      {archiving && (
        <Confirm t={t} title={t("viewArchiveTitle", { count: props.countOf(archiving), list: props.title })} yes={t("viewArchiveYes")} danger stay onClose={() => setArchiving(null)}
          onYes={() => (setArchiving(null), props.onArchive(archiving))}>
          <p>{sentencePlaces({ view: <strong>{called(archiving)}</strong>, list: <strong>{props.title}</strong> }, (at) => t("viewArchiveHelp", at))}</p>
        </Confirm>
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
function ViewDialog(props: { columns: Column[]; onClose: () => void; onSave: (view: Partial<View>) => Promise<void> }) {
  const { t } = useList();
  const [name, setName] = useState("");
  const [type, setType] = useState<"table" | "board">("table");
  const [by, setBy] = useState("");
  const [going, setGoing] = useState(false);
  const groups = props.columns.filter(canGroup);
  const title = t("newView");
  const ready = name.trim() !== "" && (type === "table" || by !== "");
  const save = () => {
    if (!ready) return;
    setGoing(true);
    void props.onSave({ name: name.trim(), type, group_by: by || undefined, show_completed_items: true }).finally(() => setGoing(false));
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
          <button type="button" className="m-green" disabled={!ready || going} onClick={save}>{t("create")}</button>
        </div>
      </div>
    </Over>
  );
}
