import { Fragment, useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Trans, useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import type {
  DatabaseToolbarTemplateMetadataWire,
  DatabaseToolbarTemplateRepeatWire,
} from "@/databaseToolbarConfigWire.generated";
import { ComposeIcon, Copy, CountChevronDown, DotsHorizontal, DragHandleIcon, FileBlank, FlagIcon, ICON_SIZES, MenuIcon, Plus, RepeatIcon, SplitChevronDown, Trash } from "@/icons/leafen";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { graphPositionBetween } from "@/lib/graphPosition";
import { arrangeMenu, type MenuLine } from "@/lib/menuOrder";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, placeBeside, popoverAnchorOf, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { scrollKeyWalkedRow } from "@/lib/menuKeyScroll";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { useDragReorder, type DragReorder } from "@/lib/useDragReorder";
import { EdgeFadeRows } from "../EdgeFadeRows";
import { PageActionSearch } from "../PageActionSearch";
import { PhoneTemplateSheet } from "./PhoneTemplateSheet";
import { DatabaseTemplateRepeatChooser, templateRepeatLabel, templateRepeatTip } from "./DatabaseTemplateRepeatChooser";
import { toolbarListFit } from "./databaseToolbarModel";
import { databaseViewLabels } from "./databaseViewLabels";
import { TemplateIconGlyph } from "./databaseViewShared";
import { useTemplateDisplayName } from "./untitledRowName";
import styles from "./databaseSheet";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { GuideHelpButton } from "@/components/GuideHelp";
import { ownWords } from "@/lib/textDirection";

/** Whether a database's templates were read, or kept here from a read before; "away" while the server isn't there to give them. */
export type TemplatesRead = boolean | "away";

/** What its template menu says in place of them: none yet what they are for, unread that they can't be read now — that alone, nothing there to press — or nothing while they are. */
export function templatesNoneWords(read: TemplatesRead | undefined, t: TFunction): string | null {
  return read === "away" ? t("settingsErrors:readUnanswered") : read === false ? null : databaseViewLabels().sheetTemplatesHint;
}

/** What the template menu lists and does, wherever it opens. */
export type DatabaseTemplateMenuActions = {
  /** The database the menu's head names. */
  databaseTitle: string;
  templates: readonly DatabaseToolbarTemplateMetadataWire[];
  /** Whether they were read (templatesUnreadWords); unset, they were. */
  templatesRead?: TemplatesRead;
  /** Whether a page may be made from the menu. */
  writable: boolean;
  /** Whether its templates may be made, changed or chosen as the default; unset, as writable. */
  templatesWritable?: boolean;
  onCreateRow(templateId?: string): void;
  onCreateTemplate(): void;
  onDeleteTemplate(templateId: string): void;
  onDuplicateTemplate(templateId: string): void;
  onEditTemplate(templateId: string): void;
  /** A template dragged to a new place, at `position` between its new neighbours. */
  onMoveTemplate(templateId: string, position: string): void;
  /** "사이드바에 단축키 추가": a sidebar shortcut making a page in this database. */
  onAddShortcut?(): void;
  /** The template this view's new pages start from (viewDefaultTemplate), the empty page when undefined. */
  defaultTemplateId?: string;
  /** "기본으로 설정" on a template, or on the empty page (null): it asks how far the default reaches, true once answered. */
  onChooseDefault(templateId: string | null): void | Promise<boolean>;
  onSetRepeat(templateId: string, repeat: DatabaseToolbarTemplateRepeatWire | null): void;
};

export function DatabaseTemplateMenu({ open, onToggle, onClose, phone = false, ...actions }: DatabaseTemplateMenuActions & {
  open: boolean;
  onToggle(trigger: HTMLElement, modality: "pointer" | "keyboard"): void;
  onClose(): void;
  /**
   * On a phone "⌄" opens a half sheet: "데이터베이스 템플릿" over a gray
   * line saying what templates are, the templates, and "+ 새 템플릿" in
   * gray, each in a group of its own.
   */
  phone?: boolean;
}) {
  const labels = databaseViewLabels(), { t } = useTranslation(["databaseView", "settingsErrors"]);
  // Its "⌄" is a phone's thin chevron where the toolbar is a phone's (its 18px, DatabaseToolbar.module.css).
  const thinArrow = useSidebarLayout(true).phone;
  const { templates, writable, onCreateRow, onCreateTemplate, onChooseDefault, onEditTemplate, onDuplicateTemplate, onDeleteTemplate, onSetRepeat } = actions;
  // A deleted template is in the trash, not here.
  const available = templates.filter((template) => !template.deleted);
  const defaultTemplate = available.find((template) => template.id === actions.defaultTemplateId);
  // A layer like the toolbar's other menus, focus in its first field: Escape
  // and a press outside close it. Its top 4px under the "새로 만들기 ▾" it opens
  // from, its end on that button's, whole in the window (toolbarListFit).
  const menuRef = useRef<HTMLDivElement>(null);
  const splitRef = useRef<HTMLDivElement>(null), arrowRef = useRef<HTMLButtonElement>(null);
  const layer = { kind: "menu", restoreFocus: false, inside: () => [arrowRef.current], onOutsidePress: onClose, initialFocus: "first", onEscape: onClose } as const;
  const { zIndex } = useOverlayLayer(open && phone, { ...layer, ref: menuRef });
  const place = usePopoverPlacement(menuRef, open && !phone
    ? (size, viewport) => placeAround(popoverAnchorOf(splitRef.current!), size, viewport, { align: "end", gap: 4, margin: 8, ...toolbarListFit(viewport.height, "templates") }) : null,
  [open], undefined, layer);
  const away = actions.templatesRead === "away";
  const sheet = open && phone ? (
    <PhoneTemplateSheet templates={available} noneWords={templatesNoneWords(actions.templatesRead, t)} defaultTemplate={defaultTemplate}
      writable={!away && (actions.templatesWritable ?? writable)} sheetRef={menuRef} zIndex={zIndex}
      onClose={onClose} onCreateRow={onCreateRow} onCreateTemplate={onCreateTemplate} onChooseDefault={onChooseDefault} onEditTemplate={onEditTemplate}
      onDuplicateTemplate={onDuplicateTemplate} onDeleteTemplate={onDeleteTemplate} onSetRepeat={onSetRepeat} onAddShortcut={away ? undefined : actions.onAddShortcut} />
  ) : null;
  return (
    <div ref={splitRef} className={`${styles.toolbarPopoverWrap} ${styles.newTemplateSplit}`} data-database-new-row>
      <button type="button" className={styles.newTemplateButton} data-types-next="" disabled={!writable}
        onClick={() => onCreateRow(defaultTemplate?.id)}>
        <Plus size="small" /> {labels.toolbarNew}
      </button>
      {/* Named "추가 옵션 더 보기" / "More add options" here. */}
      <button ref={arrowRef} type="button" className={styles.newTemplateArrow} disabled={!writable}
        aria-label={labels.chooseDatabaseTemplate} aria-haspopup="dialog" aria-expanded={open} data-database-new-row-menu
        onClick={(event) => onToggle(event.currentTarget, event.detail === 0 ? "keyboard" : "pointer")}>
        <SplitChevronDown thin={thinArrow} aria-hidden="true" />
      </button>
      {sheet}
      {phone || !open ? null : createPortal(
        <div ref={menuRef} className={`${styles.toolbarMenu} ${styles.templateMenu}`} role="dialog" style={popoverPlacementStyle(place)}
          aria-label={labels.newDatabasePage} data-database-template-menu>
          {away ? <p className={styles.templateMenuHint}>{templatesNoneWords("away", t)}</p> : <TemplateMenuContent {...actions} onClose={onClose} />}
        </div>, document.body)}
    </div>
  );
}

// The rows after the templates the menu's arrows shade (TemplateMenuContent), apart from any template's id.
const LEAD_EMPTY = "lead:empty", LEAD_NEW = "lead:new", LEAD_SHORTCUT = "lead:shortcut";
// How many templates the menu holds before it leads with "필터…" (TemplateMenuContent).
const TEMPLATE_FILTER_FROM = 7;
// A template's picked icon in its menu row; one with none shows a page's document at a page
// icon's 18.
const TEMPLATE_ICON_PIXELS = 19.2;

/**
 * The template menu's list: "템플릿 〈database〉", each template with "기본"
 * when it is the default and its "⋯", the empty page as "비어 있음" (the
 * default while no template is), then "+ 새 템플릿" and "사이드바에 단축키 추가". A
 * template's repeat is its editor's "복제 주기".
 */
function TemplateMenuContent({ databaseTitle, templates, templatesRead, writable: pagesWritable, templatesWritable, defaultTemplateId, onCreateRow, onCreateTemplate,
  onDeleteTemplate, onDuplicateTemplate, onEditTemplate, onMoveTemplate, onAddShortcut, onChooseDefault, onSetRepeat, onClose }: DatabaseTemplateMenuActions & { onClose(): void }) {
  // What the menu changes of its templates goes by who may change them.
  const writable = templatesWritable ?? pagesWritable;
  const labels = databaseViewLabels();
  const { t } = useTranslation(["databaseView", "settingsErrors"]);
  const available = templates.filter((template) => !template.deleted), noneWords = templatesNoneWords(templatesRead, t);
  const defaultTemplate = available.find((template) => template.id === defaultTemplateId);
  // One made with no name reads as its database's untitled pages do.
  const nameOf = useTemplateDisplayName(available);
  // From seven templates a "필터…" field leads the list, the caret in it as the menu opens. What is typed
  // keeps the templates whose names hold it, case aside, without drag handles or "비어 있음", "+ 새 템플릿" staying.
  const [query, setQuery] = useState("");
  const filterRef = useRef<HTMLInputElement>(null);
  const filtered = available.length >= TEMPLATE_FILTER_FROM && query !== "";
  const shown = filtered ? available.filter((template) => nameOf(template).toLocaleLowerCase().includes(query.toLocaleLowerCase())) : available;
  // ↓ and ↑ shade the menu's rows in turn — its templates, "비어 있음", "+ 새 템플릿", "사이드바에 단축키 추가" —
  // round from the last to the first, wherever its focus is: the "필터…" field keeping its ring and its caret,
  // the "?" it opened on by the pointer, a row's "⋯" (from that row, as after "기본으로 설정" is answered). Enter
  // does what the shaded row does; a row still found as the words change stays shaded.
  const leads: { key: string; run(): void }[] = [...shown.map((template) => ({ key: template.id, run: () => onCreateRow(template.id) })),
    ...(filtered || available.length === 0 ? [] : [{ key: LEAD_EMPTY, run: () => onCreateRow("") }]),
    ...(writable ? [{ key: LEAD_NEW, run: onCreateTemplate }] : []),
    ...(onAddShortcut ? [{ key: LEAD_SHORTCUT, run: () => { onClose(); onAddShortcut(); } }] : [])];
  const [litKey, setLitKey] = useState<string | null>(null);
  const lit = leads.findIndex(({ key }) => key === litKey);
  const listKeys = useRef((_event: globalThis.KeyboardEvent) => {});
  listKeys.current = (event) => {
    if (event.defaultPrevented || imeComposing(event) || event.altKey || event.metaKey || event.ctrlKey || !leads.length) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      const row = event.target instanceof Element ? event.target.closest("[data-template-lead]")?.getAttribute("data-template-lead") : null;
      const from = lit >= 0 ? lit : leads.findIndex(({ key }) => key === row);
      setLitKey(leads[from < 0 ? (step > 0 ? 0 : leads.length - 1) : (from + step + leads.length) % leads.length].key);
    } else if (fieldEnter(event) && lit >= 0) {
      event.preventDefault();
      leads[lit].run();
    }
  };
  // Its own keys only: a row's "⋯" menu and the repeat chooser are drawn outside it, with keys of their own.
  const headRef = useRef<HTMLDivElement>(null);
  const menuOf = () => headRef.current?.closest<HTMLElement>("[data-database-template-menu]") ?? null;
  useEffect(() => {
    const menu = menuOf();
    const keys = (event: globalThis.KeyboardEvent) => listKeys.current(event);
    menu?.addEventListener("keydown", keys);
    return () => menu?.removeEventListener("keydown", keys);
  }, []);
  const litAt = (key: string) => litKey === key && lit >= 0 ? "true" : undefined;
  // The row shaded by the keys is the one shaded: a row's "⋯" keeping the focus no longer shades its own.
  useEffect(() => {
    const menu = menuOf();
    menu?.toggleAttribute("data-rows-walked", lit >= 0);
    if (lit >= 0) scrollKeyWalkedRow(menu?.querySelector<HTMLElement>("[data-lit='true']"), menu);
  }, [lit]);
  // A template is dragged by its handle to another place: its order is the
  // database's, so everyone sees it.
  const reorderId = useId();
  const reorder = useDragReorder(`database-template-menu:${reorderId}`, (sourceId, targetId, side) => {
    const rest = available.filter((template) => template.id !== sourceId), at = rest.findIndex((template) => template.id === targetId);
    if (at < 0) return;
    const [before, after] = side === "before" ? [rest[at - 1], rest[at]] : [rest[at], rest[at + 1]];
    try {
      onMoveTemplate(sourceId, graphPositionBetween(before?.position, after?.position));
    } catch {
      // Two templates kept at one place have no room between them; the order stays.
    }
  }, { live: true });
  return <>
    <div ref={headRef} className={styles.templateMenuHead}>
      <Trans t={t} i18nKey="templateMenu.titleFor" values={{ name: databaseTitle }} components={{ b: <span {...ownWords()} /> }} />
      <GuideHelpButton place="templates" words="help" mark="regular" />
    </div>
    {available.length >= TEMPLATE_FILTER_FROM ? <PageActionSearch className={styles.templateMenuFilter} label={t("templateMenu.filter")}
      value={query} inputRef={filterRef} marker="template-menu-filter" onChange={setQuery} /> : null}
    {/* Short of room, the templates alone scroll, fading at each end they run on past: the head over them and what
        follows them stay in sight. */}
    {shown.length ? <EdgeFadeRows className={styles.templateMenuList}>
    {shown.map((template, index) => (
      <TemplateMenuRow key={template.id} lead={template.id} icon={<TemplateIconGlyph icon={template.icon} empty={!template.hasContent}
        pixels={template.icon.trim() ? TEMPLATE_ICON_PIXELS : ICON_SIZES.page} />}
        drag={writable && !filtered ? { reorder, id: template.id, above: available[index - 1]?.id, below: available[index + 1]?.id } : undefined}
        moreTip={t("templateMenu.editTip")} bare={filtered} lit={Boolean(litAt(template.id))}
        name={nameOf(template)} isDefault={template.id === defaultTemplate?.id}
        onUse={() => onCreateRow(template.id)} actions={writable ? [
          // Its row opens the repeat chooser itself.
          { key: "repeat", label: t("templateMenu.repeat"), icon: <RepeatIcon size="regular" />, run: () => undefined,
            value: templateRepeatLabel(template, t) },
          // It asks how far it reaches, on the default too.
          { key: "default", label: t("templateMenu.setDefault"), icon: <FlagIcon size="regular" />, run: () => onChooseDefault(template.id) },
          { key: "edit", label: t("templateMenu.edit"), icon: <ComposeIcon size="regular" />, run: () => onEditTemplate(template.id) },
          { key: "duplicate", label: t("templateMenu.duplicate"), icon: <Copy size="regular" />, run: () => onDuplicateTemplate(template.id) },
          { key: "delete", label: t("templateMenu.delete"), icon: <Trash size="regular" />, run: () => onDeleteTemplate(template.id) },
        ] : []} repeat={writable ? { template, onSave: (repeat) => onSetRepeat(template.id, repeat) } : undefined} />
    ))}
    {filtered ? null : <TemplateMenuRow lead={LEAD_EMPTY} icon={<FileBlank size="page" aria-hidden="true" />} name={t("templateMenu.empty")} isDefault={!defaultTemplate} lit={Boolean(litAt(LEAD_EMPTY))}
      moreTip={t("templateMenu.viewTip")}
      onUse={() => onCreateRow("")} actions={writable
        ? [{ key: "default", label: t("templateMenu.setDefault"), icon: <FlagIcon size="regular" />, run: () => onChooseDefault(null) }] : []} />}
    </EdgeFadeRows> : null}
    {/* With no template yet, what templates are for in gray, and no "비어 있음"; unread, why none show. */}
    {available.length === 0 && noneWords ? <p className={styles.templateMenuHint}>{noneWords}</p> : null}
    {/* Who reads the templates is offered no new one. */}
    {writable ? <>
      <div className={styles.templateSectionDivider} />
      <button type="button" className={styles.templateNewItem} data-template-lead={LEAD_NEW} data-lit={litAt(LEAD_NEW)} onClick={onCreateTemplate}>
        <Plus size="regular" /> {labels.newTemplate}
      </button>
    </> : null}
    {onAddShortcut ? <>
      <div className={styles.templateSectionDivider} />
      <button type="button" className={styles.templateNewItem} data-template-menu-add-shortcut data-template-lead={LEAD_SHORTCUT} data-lit={litAt(LEAD_SHORTCUT)}
        onClick={() => { onClose(); onAddShortcut(); }}>
        <MenuIcon size="regular" aria-hidden="true" /> {t("templateMenu.addShortcut")}
      </button>
    </> : null}
  </>;
}

/**
 * The same list beside a menu's row, as the narrow window's settings menu
 * opens it from "페이지 템플릿 ›".
 */
export function DatabaseTemplateMenuBeside({ anchor, onClose, ...actions }: DatabaseTemplateMenuActions & { anchor: DOMRect; onClose(): void }) {
  const labels = databaseViewLabels();
  const menuRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(menuRef, (size, viewport) => placeBeside(anchor, size, viewport, { gap: 0, marginY: 8, cap: toolbarListFit(viewport.height, "templates").cap }),
    [anchor], undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose });
  if (typeof document === "undefined") return null;
  return createPortal(
    <div ref={menuRef} className={`${styles.toolbarMenu} ${styles.templateMenu}`} role="dialog" aria-label={labels.newDatabasePage}
      data-database-template-menu data-beside="true" style={popoverPlacementStyle(place)}>
      <TemplateMenuContent {...actions} onClose={onClose} />
    </div>,
    document.body,
  );
}

type TemplateMenuAction = { key: MenuLine; label: string; icon: React.ReactNode; value?: string; run(): void | Promise<boolean> };

/**
 * A row of the template menu: using it makes a page from it; its "⋯" holds
 * its actions, in a 250px menu left of the "⋯".
 */
function TemplateMenuRow({ lead, icon, name, isDefault, onUse, actions, repeat, drag, moreTip, bare = false, lit = false }: {
  /** Which of the menu's rows it is to its arrows: its template's id, or the empty page's. */
  lead: string;
  icon: React.ReactNode; name: string; isDefault: boolean; onUse(): void; actions: TemplateMenuAction[];
  /** Shaded by the menu's arrows. */
  lit?: boolean;
  /** Found by "필터…": no handle's room before its mark, which starts 8px in. */
  bare?: boolean;
  /** Its handle and its place in the live reorder, for a template the menu may move. */
  drag?: { reorder: DragReorder; id: string; above?: string; below?: string };
  /** The "⋯"'s tip above it, "이 템플릿 편집", as the empty page's "이 템플릿 보기". */
  moreTip?: string;
  /** "복제 주기" opens its list under its own line, the menu kept open. */
  repeat?: { template: DatabaseToolbarTemplateMetadataWire; onSave(repeat: DatabaseToolbarTemplateRepeatWire | null): void };
}) {
  const { t } = useTranslation("databaseView");
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null), menuRef = useRef<HTMLDivElement>(null);
  const parts = arrangeMenu("plain", actions, (action) => action.key);
  // Over the page, not inside the scrolling templates: 12px left of
  // the "⋯", its top on the button's.
  const place = usePopoverPlacement(menuRef, open && buttonRef.current
    ? (size, viewport) => placeBeside(popoverAnchorOf(buttonRef.current!), size, viewport, { prefer: "left", gap: 12 }) : null,
  [open], undefined, { kind: "menu", onEscape: () => setOpen(false), onOutsidePress: () => setOpen(false),
    inside: () => [buttonRef.current], returnFocusRef: buttonRef });
  const [choosing, setChoosing] = useState(false), chooserRef = useRef<HTMLDivElement>(null);
  // Right under its "복제 주기" line, its start on the line's.
  const repeatRow = choosing && open ? menuRef.current?.querySelector("[data-template-action='repeat']") : null;
  const chooserPlace = usePopoverPlacement(chooserRef, repeatRow
    ? (size, viewport) => placeAround(popoverAnchorOf(repeatRow), size, viewport, { align: "start", gap: 0 }) : null,
  // The chooser keeps its own layer: Escape and a press outside ask before dropping a change.
  [choosing, open], undefined, false);
  // A repeating template's blue mark before its "⋯" opens its "주기 편집" under it.
  const repeatTip = repeat ? templateRepeatTip(repeat.template, t) : "";
  const [marked, setMarked] = useState(false), markRef = useRef<HTMLButtonElement>(null), markChooserRef = useRef<HTMLDivElement>(null);
  const markPlace = usePopoverPlacement(markChooserRef, marked && markRef.current
    ? (size, viewport) => placeAround(popoverAnchorOf(markRef.current!), size, viewport, { align: "start", gap: 2 }) : null,
  [marked], undefined, false);
  // Opened by the pointer it lights no row till the pointer or a key moves in, from the keyboard its first.
  const menu = useNativeMenu({ items: parts.flatMap((part) => part.rows), open, menuRef, label: t("templateMenu.actions", { name }), keyOf: (action) => action.key, quietOnPointer: true,
    textOf: (action) => action.label, onAction: (action) => {
      if (action.key === "repeat" && repeat) { setChoosing(true); return; }
      // "기본으로 설정" asks over this menu, kept open behind the question: an answer closes it and gives the
      // focus to the row's "⋯", "취소" leaves it open with the focus back on its row.
      const asked = action.key === "default" ? action.run() : undefined;
      if (!asked) { setOpen(false); if (action.key !== "default") action.run(); return; }
      void asked.then((answered) => {
        if (!answered) return;
        setOpen(false);
        giveFocusBack({ to: () => buttonRef.current, keepScroll: true });
      });
    } });
  return (
    <div {...drag?.reorder.row(drag.id)} className={styles.templateMenuRow} data-template-menu-row data-template-lead={lead}
      data-open={open ? "true" : undefined} data-bare={bare || undefined} data-lit={lit ? "true" : undefined} data-repeating={repeatTip ? "true" : undefined}>
      {drag ? <button type="button" {...drag.reorder.handle(drag.id, true, { above: drag.above, below: drag.below })}
        className={styles.templateMenuHandle} aria-label={t("templateMenu.move", { name })}>
        <DragHandleIcon size="small" aria-hidden="true" />
      </button> : null}
      <button type="button" className={styles.templateMenuUse} onClick={onUse}>
        <span className={styles.templateIcon}>{icon}</span>
        <span className={styles.templateMenuName}>{name}</span>
        {isDefault ? <span className={styles.templateMenuBadge}>{t("templateMenu.default")}</span> : null}
      </button>
      {repeatTip ? <button ref={markRef} type="button" className={styles.templateMenuRepeat} aria-haspopup="dialog" aria-expanded={marked}
        aria-label={repeatTip} title={repeatTip} data-tip-side="top" onClick={() => setMarked((value) => !value)}>
        <RepeatIcon size="small" aria-hidden="true" />
      </button> : null}
      {actions.length ? <button ref={buttonRef} type="button" className={styles.templateMenuMore} aria-haspopup="menu" aria-expanded={open}
        aria-label={t("templateMenu.actions", { name })} title={moreTip} data-tip-side="top"
        onClick={() => setOpen((value) => !value)}>
        <DotsHorizontal size="small" aria-hidden="true" />
      </button> : null}
      {open ? createPortal(<div {...menu.menuProps} ref={menuRef} className={styles.templateMenuActions}
        style={{ position: "fixed", ...popoverPlacementStyle(place) }}>
        {parts.map((part, at) => part.rows.map((action, index) => (
          <Fragment key={action.key}>
          {at > 0 && index === 0 ? <div className={styles.templateMenuActionRule} role="separator" /> : null}
          <NativeMenuItem state={menu.state} itemKey={action.key} className={styles.templateMenuAction} data-template-action={action.key}>
            {({ labelProps }) => <>
              <span className={styles.templateMenuActionIcon} aria-hidden="true">{action.icon}</span>
              <span {...labelProps}>{action.label}</span>
              {action.value ? <span className={styles.templateMenuActionValue}>{action.value}<CountChevronDown size="tiny" aria-hidden="true" /></span> : null}
            </>}
          </NativeMenuItem>
          </Fragment>
        )))}
      </div>, document.body) : null}
      {open && choosing && repeat ? createPortal(
        <DatabaseTemplateRepeatChooser template={repeat.template} boxRef={chooserRef}
          placement={{ position: "fixed", ...popoverPlacementStyle(chooserPlace) }} onClose={() => setChoosing(false)}
          // Saving goes back to the "⋯" menu, which shows the new value.
          onSave={(next) => { setChoosing(false); repeat.onSave(next); }} />, document.body) : null}
      {marked && repeat ? createPortal(
        <DatabaseTemplateRepeatChooser template={repeat.template} boxRef={markChooserRef}
          placement={{ position: "fixed", ...popoverPlacementStyle(markPlace) }} onClose={() => setMarked(false)}
          onSave={(next) => { setMarked(false); repeat.onSave(next); }} />, document.body) : null}
    </div>
  );
}
