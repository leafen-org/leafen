import { type ComponentProps, type ReactNode, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { PhotoIcon, SmileyIcon } from "@/icons/leafen";
import type { DataSourceIcon as DatabaseIcon } from "@/lib/nativeDatabaseViewProductAdapter";
import type { WorkspaceFileTarget } from "@/lib/storage";
import type { TextSpan } from "@/lib/types";
import { nextCover } from "@/lib/covers";
import { inlineDatabasePlaceholderTitle } from "../editor/databaseTitles";
import type { DatabaseDescriptionParts } from "./DatabaseDescription";
import headerStyles from "./PageHeader.module.css";
import { randomPageIcon } from "./PageHeader";
import { hasExplicitPageIcon, PageIcon } from "./PageIcon";
import { PageIconPicker } from "./PageIconPicker";
import { usePageHeadSheet } from "./PageHeadSheetPickers";
import { PageRenamePopover } from "./PageRenamePopover";
import { onPageRenameRequest } from "./pageRenameRequest";
import { DatabaseTitleField, DatabaseTitleText } from "../database/DatabaseTitleField";
import { DatabaseTitleIcon } from "../database/DatabaseTitleIcon";
import styles from "./InlineDatabasePageTitle.module.css";

/**
 * An inline database opened alone as a page: its icon and name as the
 * page's title, as Notion's (seen 2026-10-01). Renaming it renames the
 * database. Over its title "아이콘 추가" gives the database an icon, which
 * the database's title shows wherever it is; the icon opens its picker.
 * The database's description sits under it, its control beside "아이콘 추가".
 * The top bar's last piece renames it from the rename popover (seen 2026-10-27).
 */
export function InlineDatabasePageTitle({ title: savedTitle, titleSpans: savedSpans, icon, name = "shown", nameAsked = false, placeholder: givenPlaceholder, readOnly,
  onTitleChange, onTitleShown, onIconChange, uploadTarget, cover, description, verifyControl, verificationNote }: {
  title: string;
  /** The name's formatting, which it shows and edits, as Notion's (seen 2026-11-07). */
  titleSpans?: readonly TextSpan[];
  /**
   * Whether its large name shows: a linked database's only once it has a
   * name of its own, as Notion's (seen 2026-10-15) — "↗ 〈source〉" under it
   * names it meanwhile; a view block's — a dashboard's, a link's still
   * waiting for its source — never, its icon standing alone over its views,
   * which may show their own title row (seen 2026-11-09).
   */
  name?: "shown" | "onceNamed" | "none";
  /**
   * A peek opening on its title while it has no name (PagePeek): its name's
   * field waits, unseen, for that caret; while the caret is in it, it shows
   * empty, its placeholder the name it goes by, and it goes again once the
   * caret leaves it unnamed — as Notion's side peek of an unnamed linked
   * database (seen 2026-12-07 in Chrome).
   */
  nameAsked?: boolean;
  /** What it shows while untitled: "새 데이터베이스", or its sources' names (untitledDatabaseSourcesName). */
  placeholder?: string;
  icon: ComponentProps<typeof PageIcon>["page"];
  readOnly: boolean;
  onTitleChange: (title: string, spans?: TextSpan[]) => void;
  /**
   * Its rename box's words at each key, where it heads a page named by it
   * (a linked database's own page, a view block's): shown in the window, the
   * path and the sidebar before they are saved, as a page's title typed is —
   * as Notion's tab follows each letter typed there (seen 2026-12-07 in
   * Chrome, two tabs at two times). Without, the box writes its name at each
   * key, as its large name does, and the window named by it follows.
   */
  onTitleShown?: (title: string) => void;
  onIconChange?: (icon: DatabaseIcon) => void;
  uploadTarget?: WorkspaceFileTarget;
  /** Its cover, which "커버 추가" gives it while it has none. */
  cover?: { current: string; onChange(change: { cover: string; coverPosition: number }): unknown };
  description?: DatabaseDescriptionParts;
  /** "인증 추가", as a page's header has it. */
  verifyControl?: ReactNode;
  /** Why its verification couldn't be read, above the title; its "인증됨" is in the top bar (TopBar). */
  verificationNote?: ReactNode;
}) {
  const placeholder = givenPlaceholder || inlineDatabasePlaceholderTitle();
  // The words its rename box names the page by as they are typed (onTitleShown): its large name follows
  // them, plain, as a page's title follows its rename box; the name as saved again once the box closes.
  const [typedName, setTypedName] = useState<string | null>(null);
  const title = typedName ?? savedTitle, titleSpans = typedName === null ? savedSpans : undefined;
  const showTyped = onTitleShown ? (typed: string) => { setTypedName(typed); onTitleShown(typed); } : undefined;
  // Its unnamed field, waiting for a peek's caret (nameAsked) or with the caret — kept while its words are
  // cleared there; a name given shows it anyway.
  const [nameField, setNameField] = useState<"waiting" | "focused" | null>(nameAsked && name === "onceNamed" ? "waiting" : null);
  const nameShown = name === "shown" || (name === "onceNamed" && (Boolean(title.trim()) || nameField === "focused"));
  const nameWaiting = !nameShown && nameField === "waiting" && !readOnly;
  const { t } = useTranslation("pageHeader");
  const [pickerOpen, setPickerOpen] = useState(false);
  const iconButtonRef = useRef<HTMLButtonElement>(null);
  const hasIcon = hasExplicitPageIcon(icon);
  const editableIcon = !readOnly && onIconChange ? onIconChange : undefined;
  const [renameAt, setRenameAt] = useState<{ top: number; left: number } | null>(null);
  const pageId = uploadTarget?.pageId;
  useEffect(() => readOnly || !pageId ? undefined : onPageRenameRequest((request) => {
    if (request.pageId === pageId) setRenameAt(request.at);
  }), [pageId, readOnly]);

  function change(next: DatabaseIcon) {
    editableIcon?.(next);
    setPickerOpen(false);
    window.requestAnimationFrame(() => iconButtonRef.current?.focus());
  }

  // As a page's, "아이콘 추가" gives a random emoji and opens the picker on it.
  function addIcon() {
    editableIcon?.({ icon: randomPageIcon(), iconType: "emoji" });
    setPickerOpen(true);
  }

  const onAddCover = !readOnly && cover && !cover.current ? () => void cover.onChange({ cover: nextCover(""), coverPosition: 50 }) : undefined;
  // A phone's options are rows of the page's "…" sheet, as a page's and a full-page database's (usePageHeadSheet).
  const sheet = usePageHeadSheet(pageId, {
    icon: editableIcon && uploadTarget ? { current: icon, uploadTarget, onChange: editableIcon } : undefined,
    cover: !readOnly && cover && uploadTarget ? { current: cover.current, uploadTarget, onChange: cover.onChange } : undefined,
    description: description?.sheet,
  });
  const rowOptions = !sheet.inSheet;

  const picker = pickerOpen && editableIcon ? (
    <PageIconPicker
      pageIcon current={icon}
      placement={hasIcon ? "anchored" : "inline"}
      uploadTarget={uploadTarget}
      onPick={(emoji) => change({ icon: emoji, iconType: "emoji" })}
      onPickImage={(url) => change({ icon: url, iconType: "image" })}
      onPickCustomEmoji={(emoji) => change({ icon: emoji.id, iconType: "custom_emoji" })}
      onPickBuiltInIcon={(value) => change({ icon: value, iconType: "icon" })}
      onRemove={() => change({ icon: "", iconType: "none" })}
      onClose={() => setPickerOpen(false)}
    />
  ) : null;

  return (
    <div className={styles.title} data-inline-database-page-title data-nameless={nameShown ? undefined : "true"} data-name-waiting={nameWaiting ? "true" : undefined}
      data-options-in-sheet={sheet.inSheet ? "true" : undefined}>
      {rowOptions && ((editableIcon && !hasIcon) || onAddCover || description?.control || verifyControl) ? (
        <div className={styles.controls} role="toolbar" aria-label={t("pageOptions")} data-inline-database-page-controls>
          {rowOptions && editableIcon && !hasIcon ? (
            <div className={styles.addIconWrap}>
              <button ref={iconButtonRef} type="button" className={headerStyles.ctrlBtn} aria-haspopup="dialog"
                aria-expanded={pickerOpen} data-inline-database-add-icon onClick={addIcon}>
                <SmileyIcon size="tiny" weight="fill" aria-hidden="true" />
                <span>{t("addIcon")}</span>
              </button>
              {picker}
            </div>
          ) : null}
          {rowOptions && onAddCover ? (
            <button type="button" className={headerStyles.ctrlBtn} aria-label={t("addPageCover")}
              data-inline-database-add-cover onClick={onAddCover}>
              <PhotoIcon size="tiny" weight="fill" aria-hidden="true" />
              <span>{t("addCover")}</span>
            </button>
          ) : null}
          {/* Verification before the description, as Notion's (seen 2026-10-01). */}
          {verifyControl}
          {rowOptions && description?.control}
        </div>
      ) : null}
      {sheet.pickers}
      {verificationNote}
      <div className={styles.row}>
        {hasIcon ? (
          editableIcon ? (
            <span className={styles.iconWrap}>
              <DatabaseTitleIcon className={styles.icon} icon={icon} size={36} buttonRef={iconButtonRef} open={pickerOpen}
                onOpenChange={setPickerOpen} onIconChange={editableIcon} uploadTarget={uploadTarget} dataAttributes={{ "data-inline-database-icon": "" }} />
            </span>
          ) : <PageIcon className={styles.glyph} page={icon} size={36} fallback="none" />
        ) : null}
        {!nameShown && !nameWaiting ? null : readOnly ? (
          // Locked or read only, an unnamed one keeps its faint "새 데이터베이스", as a page's title does — unlike its
          // inline title row, which reads it in the name's color (Notion's, seen 2026-12-08 in Chrome, two tabs at two times).
          title ? (
            <h1 className={styles.name} data-inline-database-page-name>
              <DatabaseTitleText title={title} spans={titleSpans} />
            </h1>
          ) : <h1 className={styles.name} data-inline-database-page-name data-empty="true" data-placeholder={placeholder} />
        ) : (
          <DatabaseTitleField element="h1" className={styles.name} dataAttributes={{ "data-inline-database-page-name": "" }}
            value={title} spans={titleSpans} placeholder={placeholder} ariaLabel={i18next.t("databaseView:databaseTitle")}
            onTitleChange={onTitleChange} onFocus={name === "onceNamed" ? () => setNameField("focused") : undefined}
            onFinish={name === "onceNamed" ? () => setNameField(null) : undefined} />
        )}
      </div>
      {description?.field}
      {renameAt && pageId ? (
        // Its own icon, as its large one shows it — not by the page's ID, which names the page holding an inline
        // database opened alone, whose icon it would show (Notion's box shows the database's, ▦ while it has none,
        // seen 2026-12-07 in Chrome, two tabs at two times); a picture picked goes up for the page, as its large one's.
        <PageRenamePopover page={{ workspaceId: uploadTarget?.workspaceId ?? "", icon: icon.icon, iconType: icon.iconType, kind: "database" }}
          uploadTarget={uploadTarget} iconFallback="database" title={title} titleSpans={titleSpans} untitled={placeholder} at={renameAt} onTitleChange={onTitleChange}
          onTitleShown={showTyped} asTyped={!onTitleShown}
          onPresentationChange={editableIcon ? (next) => editableIcon({ icon: next.icon ?? "", iconType: (next.iconType ?? "none") as DatabaseIcon["iconType"] }) : undefined}
          onClose={() => { setRenameAt(null); setTypedName(null); }} />
      ) : null}
    </div>
  );
}
