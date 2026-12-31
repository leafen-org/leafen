import type { TFunction } from "i18next";
import type { HTMLAttributes, ReactNode, RefObject } from "react";
import { SwitchMark } from "@/components/Switch";
import type { GraphBlockType } from "@/contentGraph";
import { menuKeyHint, shortcutMenuHint } from "@/lib/menuKeyHint";
import type { KeyboardShortcutId } from "@/lib/keyboardShortcuts";
import type { TextDirection } from "@/lib/textDirection";
import { BulletedListIcon, CheckIcon, ConfettiBurstIcon, XCircleOutlineIcon } from "@/icons/leafen";
import { ACTION_ICONS } from "./blockActionMenuIcons";
import { BLOCK_DEFS } from "./blockDefinitions";
import { blockDefLabel } from "./blockDefinitionLabels";
import { BLOCK_HANDLE_BACKGROUND_COLORS, BLOCK_HANDLE_COLORS } from "./blockHandleModel";
import { blockMenuActionSearchNames, blockMenuColorSearchNames, blockMenuEnglishColorName, blockMenuFound, blockMenuGroupsBestFirst, blockTurnChoiceSearchNames } from "./blockMenuSearch";
import { backgroundListWords, recentColorListWords, recentColorWord } from "./blockSearchWords";
import { storedEditorColor } from "./colorMemory";
import { blockColorMarked, BlockColorSwatch, type BlockListFormat, type BlockSubmenu, turnChoiceChosen, turnChoiceMark } from "./BlockMenuSubmenu";
import type { BlockMenuShape } from "./blockMenuShape";
import { blockTurnChoiceLabel } from "./blockItemLabels";
import type { BlockTurnChoice } from "./blockTurnInto";
import styles from "./editorStyles.generated.module.css";
import type { EditorBlockMenuAnchor } from "./editorCommands";
import type { BlockMenuFile } from "./useBlockFileMenu";
import { databaseMenuTopRows, type BlockMenuDatabase } from "./useBlockDatabaseMenu";
import type { BlockMenuSeveral } from "./blockMenuSeveral";
import type { DimmedRowTip } from "@/lib/dimmedRowTips";
import { addFileMenuRows, fileCopyRow } from "./blockActionMenuFileRows";
import { addImageMenuRows, type BlockMenuImage, type BlockMenuImageFields } from "./blockActionMenuImageRows";
import type { BlockClickEffect } from "./blockOwnMenuRows";
import { blockMenuInOrder, type BlockMenuFoundRow, type BlockMenuRowName } from "./blockMenuOrder";
import { codeLanguageFound, codeMenuRows } from "./blockActionMenuCodeRows";
import { foundListChoices, ownFoundRows, tableHeaderRows } from "./blockActionMenuFoundRows";

export type BlockMenuPanel = "main" | "turnInline";

/** What stays with a full-page database's page as its database turns inline. */
export type DatabasePageLeftovers = { shares: number; comments: number };

export type BlockPageInAnchor = { row: DOMRect; menu: DOMRect;
  returnFocusRef: RefObject<HTMLButtonElement | null>; onLeaveList(): void };

/** A row of the block menu. */
export type BlockMenuAction = { id: BlockMenuRowName; label: string; run(): void; before?: ReactNode; content?: (labelProps: HTMLAttributes<HTMLElement>) => ReactNode;
  hint?: string; submenu?: BlockSubmenu; attributes?: HTMLAttributes<HTMLButtonElement> & Record<string, unknown>;
  /** The keys beside it, which run it while the menu is open. */
  shortcut?: KeyboardShortcutId };

export type BlockActionMenuProps = {
  activeColor: string;
  activeType: GraphBlockType | "mixed";
  // Only blocks that carry a caption offer to show it.
  captionVisible?: boolean;
  // Text blocks' "텍스트 방향", offered in a right-to-left language or when always shown.
  direction?: { active: TextDirection | null; onSelect: (direction: TextDirection) => void };
  image?: BlockMenuImage;
  emptyImage?: BlockMenuImageFields;
  file?: BlockMenuFile;
  // An inline database's own rows, replacing a block's turn, color, comment and suggest.
  database?: BlockMenuDatabase;
  // A list's "목록 형식", offered for a numbered or bulleted list item; it
  // changes the whole list. A quote's "인용 크기" takes the same place.
  listFormat?: BlockListFormat;
  selectionCount: number;
  /** Several chosen blocks' head and the rows they all take, as the first of them leads (blockMenuSeveral). */
  several?: BlockMenuSeveral;
  /** Whether "전환" offers a synced block, which it doesn't for blocks inside one (blockTurnChoices). */
  turnIntoSynced?: boolean;
  onClose: () => void;
  /** Opened by a press on the block's handle, whose block keys go to the blocks (blockMenuKeys.ts). */
  pressed?: boolean;
  /** The chosen blocks' keys, which an editable page's handle menu hands its block keys; a reader's runs its rows. */
  onBlockKey?: (event: KeyboardEvent) => void;
  onColor: (color: string) => void;
  onComment?: () => void;
  /** "편집 내용 제안": turns the page's suggesting mode on or off. */
  onSuggest?: () => void;
  /** "여기에서 발표": presents the page from the slide holding the block. */
  onPresent?: () => void;
  onCopyLink?: () => void;
  // Several blocks copy all their links instead.
  onCopyLinks?: () => void;
  onDelete: () => void;
  onDuplicate: () => void;
  // Offered for a database, whose copy may leave its rows behind.
  onDuplicateWithoutContent?: () => void;
  /** A phone's "아래에 삽입": a new line under the block, the caret in it. */
  onInsertBelow?: () => void;
  onMove: () => void;
  /** "옮기기" dimmed for want of the page's full access, with its reason beside it (useBlockMoveTip). */
  moveTip?: DimmedRowTip;
  /** The delete dimmed for a page among the blocks that the person can't edit, with its reason (pagesKeptHere.ts). */
  deleteTip?: DimmedRowTip;
  // A synced block offers a copy; a copy offers to unsync.
  onSyncedBlock?: () => void;
  syncedBlock?: "copy" | "unsync";
  // An original offers to unsync all its copies.
  onUnsyncAll?: () => void;
  toggleCaption: () => void;
  turnInto: (choice: BlockTurnChoice) => void;
  /** Opens or closes the pages "페이지 위치:" puts the blocks in, beside the turn list. */
  onPageIn?: (place: BlockPageInAnchor | null) => void;
  // An inline database offers to become a full-page database, and a
  // full-page database's page block to become an inline one, first saying
  // what stays with the page when anything does.
  onTurnDatabase?: { into: "page" | "inline"; run: () => void; leftovers?: () => Promise<DatabasePageLeftovers | null> };
  /** A simple table's "데이터베이스로 전환", first in its menu. */
  onTurnTableDatabase?: () => void;
  /** A code block's own rows, after its caption: copy, wrap and language. */
  code?: { onCopy(): void; wrap: boolean; onToggleWrap(): void; language: BlockListFormat; onFormat?: () => void };
  /** A callout's or a button's "아이콘 편집", after its color. */
  onEditIcon?: () => void;
  /** A button's "효과 클릭 ›", between its color and its icon (blockOwnMenuRows). */
  clickEffect?: BlockClickEffect;
  /** A bookmark becomes a mention of its link, and copies the link. */
  bookmark?: { onTurnMention?(): void; onCopySource(): void };
  /** A link to a page opens it in a new tab or a side peek. */
  openPage?: { onNewTab(): void; onFullPage?(): void; onSidePeek(): void };
  /** A simple table's header row and column, switched from its menu. */
  table?: { headerRow: boolean; headerColumn: boolean; onToggleHeaderRow(): void; onToggleHeaderColumn(): void; onFitWidth(): void };
  // The color shortcut opens the menu at its colors.
  initialPanel?: "main" | "color" | "turn";
  // Right-clicking a block opens the menu at the pointer, kept on screen.
  anchor?: EditorBlockMenuAnchor;
  // Who last edited the blocks, when, and their words, at the menu's foot.
  footer?: ReactNode;
  returnFocusRef?: RefObject<HTMLElement | null>;
  /** A locked page's short menu: the block's kind, its link, comment and present only. */
  readOnly?: boolean;
  /** That short menu's search: a block's own tools' "⋯" has it, and "⋮⋮" only for someone who may edit the page, while suggesting (ReadOnlyBlockHandle). */
  searchable?: boolean;
  /** In that short menu while suggesting, "삭제" suggests the block away. */
  onSuggestRemoval?: () => void;
};

/** What the open menu lends its rows: its panel and search, the blocks' common rows and its turn into a page. */
export type BlockActionMenuState = {
  t: TFunction<["blockHandle", "common", "editor"]>;
  panel: BlockMenuPanel;
  setPanel(panel: BlockMenuPanel): void;
  query: string;
  many: boolean;
  shape: BlockMenuShape;
  turnChoices: BlockTurnChoice[];
  fileMore: boolean;
  kindHead: ReactNode;
  sheet: boolean;
  touch: boolean;
  leftovers: DatabasePageLeftovers | null;
  turnDatabase(): Promise<void>;
};

export const blockTypeLabel = (type: GraphBlockType) => { const def = BLOCK_DEFS.find((candidate) => candidate.type === type); return def ? blockDefLabel(def) : type; };

export const blockMenuKeys = shortcutMenuHint;

/**
 * The block menu's rows for the blocks in hand: a locked page's short menu;
 * what its search finds; an image's, a file's, an inline database's or a
 * simple table's own menu; any other block's rows; or the question before a
 * full-page database turns inline. Each menu's rows are listed in one order,
 * whatever order they are made in here (blockMenuInOrder).
 */
export function blockActionMenuItems(props: BlockActionMenuProps, menu: BlockActionMenuState): BlockMenuAction[] {
  const { activeColor, activeType, captionVisible, direction, image, emptyImage, file, database, listFormat, readOnly, onColor, onComment, onSuggest, onPresent,
    onCopyLink, onCopyLinks, onDelete, onDuplicate, onDuplicateWithoutContent, onInsertBelow, onMove, onSyncedBlock, syncedBlock, onUnsyncAll,
    toggleCaption, turnInto, onTurnDatabase, onTurnTableDatabase, code, onEditIcon, clickEffect, bookmark, openPage, table, onSuggestRemoval, several } = props;
  const { t, panel, setPanel, query, many, shape, turnChoices, fileMore, kindHead, sheet, touch, leftovers, turnDatabase } = menu;
  const keysFor = blockMenuKeys;
  // The delete row, with its key: "삭제"; in a page's or a database's own menu, and with several chosen led by a sub-page,
  // "휴지통으로 옮기기". Its search finds either by the usual words for deleting (menuDeleteWords.ts).
  const trashing = Boolean(database) || many && several?.deleteToTrash === true;
  const deleteTitle = t(trashing ? "blockHandle:database.moveToTrash" : "blockHandle:menu.delete"), deleteHint = keysFor("deleteBlock");
  const deleteEnglish = trashing ? "move to trash" : "delete";
  const colorName = (color: string) => t(`blockHandle:colors.${color}`, { defaultValue: t("blockHandle:colors.default") });
  const colorTitle = (group: "text" | "background", color: string) => group === "text" ? t(`blockHandle:textColors.${color}`, { defaultValue: t("blockHandle:textColors.default") })
    : color === "default_background" ? t("blockHandle:colorMenu.defaultBackground") : colorName(color);
  const actions: BlockMenuAction[] = [];
  // The kind of block over a menu's rows, which are then put in order; a search's and a question's have none.
  let head: ReactNode = null;
  const add = (id: BlockMenuRowName, label: string, run: () => void, attributes?: BlockMenuAction["attributes"], hint?: string) => {
    const action: BlockMenuAction = { id, label, run, attributes, hint }; actions.push(action); return action;
  };
  // ⌘/ search's groups are apart by a line, their names closer set (EditorActionsAndMarks).
  const searchLabel = (value: string) => <div className={`${styles.menuLabel} ${styles.blockMenuSearchLabel}`}>{value}</div>;
  const searchDivider = <div className={`${styles.menuDivider} ${styles.blockMenuSearchDivider}`} role="separator" />;
  const back = (title: string) => add("back", title, () => setPanel("main"), { className: `${styles.menuItem} ${styles.submenuBack}` });
  const child = (id: BlockSubmenu, title: string) => { const action = add(id, title, () => {}); action.submenu = id; return action; };
  const keyed = (action: BlockMenuAction, id: KeyboardShortcutId) => { action.shortcut = id; action.hint = keysFor(id); return action; };
  // "여기에서 발표 [베타] ⌘⌥P".
  const presentHere = () => {
    if (!onPresent || many) return;
    const title = t("blockHandle:menu.presentHere");
    const action = add("present", title, onPresent, { "data-block-present": true }, keysFor("presentPage"));
    action.content = labelProps => <><span aria-hidden="true">{ACTION_ICONS.present}</span>
      <span {...labelProps} className={styles.menuBadged}><span>{title}</span><span className={styles.menuBadge}>{t("blockHandle:menu.beta")}</span></span></>;
  };
  // A link to a page opens it in a new tab, whole in a side peek, or beside.
  const openPageRows = () => {
    if (!openPage || many) return;
    add("open-tab", t("blockHandle:database.openInNewTab"), openPage.onNewTab, undefined, keysFor("openInNewTab"));
    if (openPage.onFullPage) add("open-full", t("databaseView:openAsFullPage"), openPage.onFullPage);
    add("open-side", t("blockHandle:database.openInSidePeek"), openPage.onSidePeek, undefined, menuKeyHint("⌥Click"));
  };
  // A reader's picture or file of any kind has its editor's rows that change nothing — a picture's
  // copy, the download (any picture's; of a link, a PDF block's only), an upload's copy to Drive, a full screen where it has one, the original —
  // and a link's own link, a linked picture's too, beside the block's (ReadOnlyBlockHandle, a version's preview;
  // a guest's alike for a PDF, picture, video, audio, uploaded and linked file, an uploaded PDF or text file's, a
  // linked PDF's and a page's embed).
  const media = readOnly && !many ? image ?? file : undefined;
  const source = !many ? (image ?? file)?.onCopySource : undefined;
  const sourceRow: BlockMenuFoundRow | null = readOnly && source ? { id: "copy-source", title: t("blockHandle:media.copySourceLink"), en: "copy source link", run: source, hint: undefined } : null;
  const mediaRows = media ? ([
    image && media === image ? { id: "copy-image", title: t("blockHandle:media.copyImage"), en: "copy image", run: image.onCopyImage, hint: undefined } : null,
    image || !source || activeType === "pdf" ? { id: "download", title: t("blockHandle:media.download"), en: "download", run: media.onDownload, hint: undefined } : null,
    fileCopyRow(file, t),
    media.onFullScreen ? { id: "full-screen", title: t("blockHandle:media.fullScreen"), en: "full screen", run: media.onFullScreen, hint: keysFor("fullScreen") } : null,
    { id: "view-original", title: t("blockHandle:media.viewOriginal"), en: "view original", run: media.onViewOriginal, hint: undefined },
  ] satisfies (BlockMenuFoundRow | null)[]).filter((action) => action !== null) : [];
  // A code block's copy of its code changes nothing either.
  const codeCopy = readOnly && code && !many ? codeMenuRows(code, t).find((row) => row.id === "copy-code") : undefined;
  if (readOnly && query.trim()) {
    // Its search finds its own rows, best match first, without heads or lines
    // ("제" finds 편집 내용 제안, then 삭제).
    const found = blockMenuFound<BlockMenuFoundRow>(query, ([
      ...mediaRows, sourceRow, codeCopy ? { ...codeCopy, hint: undefined } : null,
      onCopyLink && !many ? { id: "copy-link", title: t("blockHandle:menu.copyLinkToBlock"), en: "Copy link to block", run: onCopyLink, hint: keysFor("copyBlockLink") } : null,
      onSuggestRemoval ? { id: "delete", title: t("blockHandle:menu.delete"), en: "delete", run: onSuggestRemoval, hint: keysFor("deleteBlock") } : null,
      onComment && !many && shape.comment ? { id: "comment", title: t("blockHandle:menu.comment"), en: "comment", run: onComment, hint: keysFor("addComment") } : null,
      onSuggest && shape.suggest ? { id: "suggest", title: t("blockHandle:menu.suggestEdits"), en: "suggest edits", run: onSuggest, hint: keysFor("suggestEdits") } : null,
      onPresent && !many ? { id: "present", title: t("blockHandle:menu.presentHere"), en: "present from here", run: onPresent, hint: keysFor("presentPage") } : null,
    ] satisfies (BlockMenuFoundRow | null)[]).filter((action) => action !== null), (action) => blockMenuActionSearchNames(action.title, action.en));
    for (const action of found.items) add(action.id, action.title, action.run, undefined, action.hint);
  } else if (readOnly && !database) {
    openPageRows();
    for (const row of mediaRows) add(row.id, row.title, row.run, undefined, row.hint);
    if (sourceRow) add(sourceRow.id, sourceRow.title, sourceRow.run);
    if (codeCopy) add(codeCopy.id, codeCopy.title, codeCopy.run, codeCopy.attributes);
    if (onCopyLink && !many) add("copy-link", t("blockHandle:menu.copyLinkToBlock"),
      onCopyLink, { "data-copy-block-link": true }, keysFor("copyBlockLink"));
    if (onSuggestRemoval) add("delete", t("blockHandle:menu.delete"), onSuggestRemoval,
      { className: `${styles.menuItem} ${styles.menuItemDanger}`, "data-suggest-removal": true }, keysFor("deleteBlock"));
    if (onComment && !many && shape.comment) add("comment", t("blockHandle:menu.comment"), onComment, { "data-block-comment": true }, keysFor("addComment"));
    if (onSuggest && shape.suggest) add("suggest", t("blockHandle:menu.suggestEdits"), onSuggest, { "data-block-suggest": true }, keysFor("suggestEdits"));
    presentHere();
    head = kindHead;
  } else if (panel === "main" && query.trim()) {
    // Each group lists after those with a better match (blockMenuFound).
    const groups: { best: number; list(): void }[] = [];
    // Only what the menu itself shows is found: no turn or color where it has none.
    const turns = blockMenuFound(query, shape.turn || !many && (image || file || database) ? turnChoices : [], choice => blockTurnChoiceSearchNames(choice, blockTurnChoiceLabel(choice)),
      [t("blockHandle:menu.turnInto"), "Turn into"]);
    groups.push({ best: turns.best, list: () => { for (const [index, choice] of turns.items.entries()) {
      const action = add(`turn:${choice.key}`, blockTurnChoiceLabel(choice), () => turnInto(choice),
        { className: styles.turnItem, "data-turn-type": choice.key, role: "menuitemradio", "aria-checked": turnChoiceChosen(activeType, choice) });
      if (index === 0) action.before = searchLabel(t("blockHandle:menu.turnInto"));
      action.content = labelProps => <><span aria-hidden="true">{turnChoiceMark(choice)}</span><span {...labelProps}>{action.label}</span>
        {turnChoiceChosen(activeType, choice) ? <CheckIcon className={styles.colorCheck} size="small" aria-hidden="true" /> : null}</>;
    } } });
    // "최근 사용": the color last used, found by its own words under its list's (recentColorWord, recentColorListWords).
    const recent = image || database || file && activeType !== "file" || !shape.color ? null : storedEditorColor();
    const last = blockMenuFound(query, recent ? [recent] : [], color => blockMenuActionSearchNames(recentColorWord(), "Highlight",
      colorTitle(color.endsWith("_background") ? "background" : "text", color)), recentColorListWords(t("blockHandle:colorMenu.recent")));
    groups.push({ best: last.best, list: () => { for (const color of last.items) {
      const title = colorTitle(color.endsWith("_background") ? "background" : "text", color);
      const action = add(`recent:${color}`, title, () => onColor(color), { className: styles.colorItem, "data-block-color-recent": true, role: "menuitemradio", "aria-checked": activeColor === color }, keysFor("blockColor"));
      action.before = searchLabel(t("blockHandle:colorMenu.recent"));
      action.content = labelProps => <><BlockColorSwatch color={color} /><span {...labelProps}>{title}</span></>;
    } } });
    for (const group of image || database || file && activeType !== "file" || !shape.color ? [] : ["text", "background"] as const) {
      // "기본 배경" heads the backgrounds, as in the color submenu.
      const colors = blockMenuFound(query, group === "text" ? BLOCK_HANDLE_COLORS : ["default_background", ...BLOCK_HANDLE_BACKGROUND_COLORS],
        color => blockMenuColorSearchNames(color, [colorTitle(group, color), colorName(color), t(`editor:colors.${color}`, { defaultValue: "" }), blockMenuEnglishColorName(color)]),
        group === "text" ? [t("blockHandle:colorMenu.textColor"), "Text color"] : backgroundListWords(t("blockHandle:colorMenu.backgroundColor")));
      groups.push({ best: colors.best, list: () => { for (const [index, color] of colors.items.entries()) {
        const title = colorTitle(group, color), choice = color === "default_background" ? "default" : color;
        const action = add(`${group}:${choice}`, title, () => onColor(choice), { className: styles.colorItem, "data-block-color-choice": choice,
          "data-block-color-group": color === "default_background" ? "background" : undefined, role: "menuitemradio", "aria-checked": activeColor === color });
        if (index === 0) action.before = searchLabel(t(group === "text" ? "blockHandle:colorMenu.textColor" : "blockHandle:colorMenu.backgroundColor"));
        // The block's own color is ticked and ringed, as in the color submenu.
        const chosen = blockColorMarked(activeColor, color);
        action.content = labelProps => <><BlockColorSwatch color={color} chosen={chosen} /><span {...labelProps}>{title}</span>
          {chosen ? <CheckIcon className={styles.colorCheck} size="small" aria-hidden="true" /> : null}</>;
      } } });
    }
    // A button's "효과 클릭" choices under its name, its own checked ("confetti" finds 컨페티, "click effect" both).
    const effectNames = { confetti: "Confetti", none: "None" } as const;
    const effects = blockMenuFound(query, clickEffect && !many ? (["confetti", "none"] as const) : [], effect =>
      blockMenuActionSearchNames(t(`blockHandle:menu.clickEffects.${effect}`), effectNames[effect]), [t("blockHandle:menu.clickEffect"), "Click effect"]);
    groups.push({ best: effects.best, list: () => { for (const [index, effect] of effects.items.entries()) {
      const title = t(`blockHandle:menu.clickEffects.${effect}`), own = clickEffect?.active === effect;
      const action = add(`clickEffect:${effect}`, title, () => clickEffect?.onSelect(effect), { role: "menuitemradio", "aria-checked": own });
      if (index === 0) action.before = searchLabel(t("blockHandle:menu.clickEffect"));
      action.content = labelProps => <><span aria-hidden="true">{effect === "confetti" ? <ConfettiBurstIcon size="regular" /> : <XCircleOutlineIcon size="regular" />}</span>
        <span {...labelProps}>{title}</span>{own ? <CheckIcon className={styles.colorCheck} size="small" aria-hidden="true" /> : null}</>;
    } } });
    const editIconRow = many ? several?.onEditIcon : onEditIcon;
    const foundActions: (BlockMenuFoundRow | null)[] = [
      // "아이콘 편집" where the menu has it (a button's: "icon" finds it alone).
      editIconRow ? { id: "edit-icon", title: t("blockHandle:database.editIcon"), en: "edit icon", run: editIconRow } : null,
      // A database's turn into a page (or inline) is found as its menu shows it first (2026-11-07: it was left out).
      onTurnDatabase && !many && !database?.structureLocked ? { id: "turn-database",
        title: t(onTurnDatabase.into === "page" ? "blockHandle:menu.turnIntoPage" : "blockHandle:menu.turnIntoInline"),
        en: onTurnDatabase.into === "page" ? "turn into page" : "turn into inline", run: () => void turnDatabase() } : null,
      ...(!many && (image || file) ? [
        { id: "replace", title: t("blockHandle:media.replace"), en: "replace", run: (image ?? file)!.onReplace },
        { id: "download", title: t("blockHandle:media.download"), en: "download", run: (image ?? file)!.onDownload }, fileCopyRow(file, t),
        { id: "view-original", title: t("blockHandle:media.viewOriginal"), en: "view original", run: (image ?? file)!.onViewOriginal },
        image?.onCrop ? { id: "crop", title: t("blockHandle:media.crop"), en: "crop", run: image.onCrop } : null,
        (image ?? file)?.onFullScreen ? { id: "full-screen", title: t("blockHandle:media.fullScreen"), en: "full screen", run: (image ?? file)!.onFullScreen!,
          hint: keysFor("fullScreen") } : null,
        file?.onRename ? { id: "rename", title: t("blockHandle:media.rename"), en: "rename", run: file.onRename } : null,
      ] satisfies (BlockMenuFoundRow | null)[] : []),
      // Whatever block has them: a bookmark's or a code block's were left out of the search.
      captionVisible !== undefined && !many ? { id: "caption", title: t("blockHandle:media.caption"), en: "caption", run: toggleCaption,
        shortcut: "toggleCaption" as const } : null,
      ...code && !many ? codeMenuRows(code, t) : [],
      ...many ? [] : ownFoundRows(props, t, keysFor, sheet || touch),
      bookmark?.onTurnMention && !many ? { id: "turn-mention", title: t("blockHandle:menu.turnIntoMention"), en: "turn into mention", run: bookmark.onTurnMention } : null,
      bookmark && !many ? { id: "copy-source", title: t("blockHandle:media.copySourceLink"), en: "copy source link", run: bookmark.onCopySource } : null,
      ...(database && !many ? database.rows.filter(row => !row.disabled).map(row => ({ id: row.id, title: row.label, en: row.en, run: row.run })) : []),
      onTurnTableDatabase && !many ? { id: "table-database", title: t("blockHandle:menu.turnIntoDatabase"), en: "turn into database", run: onTurnTableDatabase } : null,
      table && !many ? { id: "fit-width", title: t("blockHandle:menu.fitWidth"), en: "fit to width", run: table.onFitWidth } : null,
      onCopyLink && !many ? { id: "copy-link", title: t(database ? "blockHandle:database.copyLink" : "blockHandle:menu.copyLinkToBlock"), en: database ? "copy link" : "Copy link to block",
        run: database?.onCopyLink ?? onCopyLink, hint: database?.onCopyLink ? undefined : keysFor("copyBlockLink") } : null,
      onCopyLinks && many ? { id: "copy-links", title: t("blockHandle:menu.copyAllLinks"), en: "copy all links", run: onCopyLinks } : null,
      ...(database?.structureLocked ? [] : [
        { id: "duplicate", title: t("blockHandle:menu.duplicate"), en: "duplicate", run: onDuplicate, hint: keysFor("duplicateBlock") },
        // Dimmed, it isn't found, as a database's dimmed rows aren't.
        ...(props.moveTip ? [] : [{ id: "move" as const, title: t("blockHandle:menu.moveTo"), en: "move to", run: onMove, hint: keysFor("moveBlock") }]),
        ...(props.deleteTip ? [] : [{ id: "delete" as const, title: deleteTitle, en: deleteEnglish, run: onDelete, hint: deleteHint }])] satisfies BlockMenuFoundRow[]),
      onComment && !many && !database && shape.comment ? { id: "comment", title: t("blockHandle:menu.comment"), en: "comment", run: onComment, hint: keysFor("addComment") } : null,
      onSuggest && !database && shape.suggest ? { id: "suggest", title: t("blockHandle:menu.suggestEdits"), en: "suggest edits", run: onSuggest, hint: keysFor("suggestEdits") } : null,
      onPresent && !many ? { id: "present", title: t("blockHandle:menu.presentHere"), en: "present from here", run: onPresent, hint: keysFor("presentPage") } : null,
    ];
    const found = blockMenuFound(query, foundActions.filter(action => action !== null), action => blockMenuActionSearchNames(action.title, action.en));
    // A code block's languages under "언어", then the actions (codeLanguageFound).
    if (!many) groups.push(...foundListChoices(query, props, t, add, searchLabel));
    groups.push(codeLanguageFound(query, code && !many ? code.language : undefined, t, add, searchLabel), { best: found.best, list: () => {
      for (const action of found.items) {
        const listed = add(action.id, action.title, action.run, action.attributes, action.hint);
        if (action.content) listed.content = action.content;
        if (action.shortcut) keyed(listed, action.shortcut);
      } } });
    // "이 앱으로 열기"'s apps, where the menu has it: each by its name and its app's, as a menu's app lines are found,
    // and every one by the row's own name, after those found by their own (blockMenuFound); after the menu's own rows
    // where they match as well, as the other menus' app lines stand (AppMenuLines).
    const openWith = t("blockHandle:media.openWith");
    const opening = blockMenuFound(query, !many && file?.openWith?.length ? file.openWith : [], app => ({ names: [], appLine: `${app.name} ${app.appName}` }),
      [openWith, "Open with"]);
    groups.push({ best: opening.best, list: () => { for (const [index, app] of opening.items.entries()) {
      const action = add(`open-with:${app.id}`, app.name, app.run, { "data-open-with-app": app.id });
      if (index === 0) action.before = searchLabel(openWith);
      action.content = labelProps => <><span aria-hidden="true">{ACTION_ICONS.openWith}</span><span {...labelProps}>{app.name}</span></>;
    } } });
    // Each group after the first opens with a line.
    let listed = 0;
    for (const group of blockMenuGroupsBestFirst(groups)) {
      const start = actions.length;
      group.list();
      if (actions.length > start && listed++ > 0) actions[start].before = <>{searchDivider}{actions[start].before}</>;
    }
  } else if (panel === "main" && image && !many) {
    head = <div className={styles.menuLabel} data-block-menu-type>{blockTypeLabel("image")}</div>;
    addImageMenuRows({ add, child, keyed, keysFor, presentHere, t },
      { image, turns: turnChoices.length, captionVisible, toggleCaption, onCopyLink, onDuplicate, onMove, onDelete, onComment, onSuggest,
        insertBelow: sheet || touch ? onInsertBelow : undefined, sheet });
  } else if (panel === "main" && file && !many) {
    head = <div className={styles.menuLabel} data-block-menu-type>{file.label ?? blockTypeLabel(activeType as GraphBlockType)}</div>;
    addFileMenuRows({ add, child, keyed, keysFor, presentHere, t },
    { file, activeType: activeType as GraphBlockType, fileMore, turns: turnChoices.length, captionVisible, toggleCaption,
      insertBelow: sheet || touch ? onInsertBelow : undefined, sheet, onCopyLink, onDuplicate, onMove, onDelete, onComment, onSuggest });
  } else if (panel === "main" && database && !many) {
    // An inline database's own menu: into a page, its icon, opening it alone,
    // its lock and "추가 옵션". No turn, color, comment or suggest.
    if (onTurnDatabase && !database.structureLocked) add("turn-database", t(onTurnDatabase.into === "page" ? "blockHandle:menu.turnIntoPage" : "blockHandle:menu.turnIntoInline"),
      () => void turnDatabase(), { "data-turn-database": onTurnDatabase.into });
    // A sub-page's menu turns and colors first; a locked page's neither.
    if (database.page && !database.structureLocked) {
      if (turnChoices.length) child("turn", t("blockHandle:menu.turnInto"));
      child("color", t("blockHandle:menu.color"));
    }
    const rowHint = (row: (typeof database.rows)[number]) => row.shortcut ? keysFor(row.shortcut) : row.hint;
    for (const row of databaseMenuTopRows(database.rows, sheet || touch ? onInsertBelow : undefined, t("blockHandle:menu.insertBelow"))) {
      const action = add(row.id, row.label, row.run, row.attributes, rowHint(row));
      if (row.switched !== undefined) {
        const on = row.switched;
        action.attributes = { ...action.attributes, role: "menuitemcheckbox", "aria-checked": on };
        action.content = (labelProps) => <><span aria-hidden="true">{ACTION_ICONS[row.id]}</span><span {...labelProps}>{row.label}</span>
          <SwitchMark on={on} className={styles.menuSwitch} /></>;
      }
    }
    if (database.rows.some(row => row.place === "more")) child("more", t("blockHandle:media.moreOptions"));
    for (const row of database.rows) if (row.place === "open") add(row.id, row.label, row.run, row.attributes, rowHint(row));
    if (database.onCopyLink ?? onCopyLink) add("copy-link", t("blockHandle:database.copyLink"), (database.onCopyLink ?? onCopyLink)!,
      { "data-copy-block-link": true }, database.onCopyLink ? undefined : keysFor("copyBlockLink"));
    // On a locked page its trash alone, its own (heldByPage).
    const { heldByPage } = database, trash = heldByPage ? heldByPage.trash : onDelete;
    if (!database.structureLocked && !heldByPage) {
      // With its content or without.
      if (onDuplicateWithoutContent) child("duplicate", t("blockHandle:menu.duplicate"));
      else add("duplicate", t("blockHandle:menu.duplicate"), onDuplicate, undefined, keysFor("duplicateBlock"));
      add("move", t("blockHandle:menu.moveTo"), onMove, undefined, keysFor("moveBlock"));
      for (const row of database.rows) if (row.place === "trash") add(row.id, row.label, row.run, row.attributes);
    }
    if (!database.structureLocked && trash) add("delete", deleteTitle, trash, { className: `${styles.menuItem} ${styles.menuItemDanger}` }, heldByPage ? undefined : deleteHint);
    presentHere();
    head = <div className={styles.menuLabel} data-block-menu-type>{database.header}</div>;
  } else if (panel === "main" && table && !many) {
    // A simple table's own menu: into a database, fit to width, its header row
    // and column switched. No turn or color.
    if (onTurnTableDatabase) add("table-database", t("blockHandle:menu.turnIntoDatabase"), onTurnTableDatabase, { "data-turn-table-database": true });
    add("fit-width", t("blockHandle:menu.fitWidth"), table.onFitWidth, { "data-table-fit-width": true });
    for (const row of tableHeaderRows(table, t)) add(row.id, row.title, row.run, row.attributes).content = row.content;
    if (onCopyLink) add("copy-link", t("blockHandle:menu.copyLinkToBlock"),
      onCopyLink, { "data-copy-block-link": true }, keysFor("copyBlockLink"));
    add("duplicate", t("blockHandle:menu.duplicate"), onDuplicate, undefined, keysFor("duplicateBlock"));
    add("move", t("blockHandle:menu.moveTo"), onMove, undefined, keysFor("moveBlock"));
    add("delete", t("blockHandle:menu.delete"), onDelete, { className: `${styles.menuItem} ${styles.menuItemDanger}` }, keysFor("deleteBlock"));
    if (onComment) add("comment", t("blockHandle:menu.comment"), onComment, { "data-block-comment": true }, keysFor("addComment"));
    if (onSuggest) add("suggest", t("blockHandle:menu.suggestEdits"), onSuggest, { "data-block-suggest": true }, keysFor("suggestEdits"));
    presentHere();
    head = <div className={styles.menuLabel} data-block-menu-type>{blockTypeLabel("table")}</div>;
  } else if (panel === "main") {
    // The rows a block's type keeps (blockMenuShape.ts).
    if (emptyImage && !many) keyed(add("imageLink", t("blockHandle:media.addImageLink"), emptyImage.onEditLink), "imageLink");
    if (onTurnTableDatabase && !many) add("table-database", t("blockHandle:menu.turnIntoDatabase"), onTurnTableDatabase, { "data-turn-table-database": true });
    if (shape.turn) child("turn", t("blockHandle:menu.turnInto"));
    if (bookmark?.onTurnMention && !many) add("turn-mention", t("blockHandle:menu.turnIntoMention"), bookmark.onTurnMention, { "data-turn-mention": true });
    if (shape.color) child("color", t("blockHandle:menu.color"));
    // A touch screen's menu has it too (a bookmark's "⋯"); a button's
    // after its own rows (a phone's sheet: 색, 효과 클릭, 아이콘 편집, 아래에 삽입).
    const insertBelow = (sheet || touch) && onInsertBelow && !many ? () => add("insert-below", t("blockHandle:menu.insertBelow"), onInsertBelow) : null;
    if (!clickEffect) insertBelow?.();
    if (listFormat && !many) {
      const title = listFormat.label ?? t("blockHandle:menu.listFormat");
      child("listFormat", title);
      // A list's "목록 형식" is marked with a bulleted list.
      if (!listFormat.label) actions[actions.length - 1].content = labelProps => <>
        <span aria-hidden="true"><BulletedListIcon size="regular" /></span><span {...labelProps}>{title}</span></>;
    }
    // A button's "효과 클릭 ›" after its color (blockOwnMenuRows).
    if (clickEffect && !many) child("clickEffect", t("blockHandle:menu.clickEffect"));
    // Several of a kind edit their icons together, and code blocks their language, after their color (blockMenuSeveral).
    const editIcon = many ? several?.onEditIcon : onEditIcon;
    if (editIcon) add("edit-icon", t("blockHandle:database.editIcon"), editIcon, many ? undefined : { "data-edit-callout-icon": true });
    if (clickEffect) insertBelow?.();
    if (many && several?.language) child("language", t("blockHandle:menu.codeLanguage"));
    if (direction) child("direction", t("blockHandle:menu.textDirection"));
    openPageRows();
    if (captionVisible !== undefined && !many && !emptyImage) keyed(add("caption", t("blockHandle:media.caption"), toggleCaption,
      { "data-block-caption": captionVisible ? "on" : "off" }), "toggleCaption");
    if (code && !many) {
      const [copy, wrap, format] = codeMenuRows(code, t);
      for (const row of [copy, wrap]) add(row.id, row.title, row.run, row.attributes).content = row.content;
      // On a phone its language and formatting are under "추가 옵션".
      if (sheet) child("more", t("blockHandle:media.moreOptions"));
      else {
        child("language", t("blockHandle:menu.codeLanguage"));
        if (format) add(format.id, format.title, format.run, format.attributes);
      }
    }
    if (syncedBlock === "copy" && onUnsyncAll && !many) keyed(add("unsync-all", t("blockHandle:menu.unsyncAllSyncedBlocks"), onUnsyncAll), "unsyncAllSynced");
    if (syncedBlock === "unsync" && onSyncedBlock && !many) keyed(add("synced", t("blockHandle:menu.unsyncSyncedBlock"), onSyncedBlock), "unsyncAllSynced");
    if (bookmark && !many) add("copy-source", t("blockHandle:media.copySourceLink"), bookmark.onCopySource);
    if (onCopyLink && !many) add("copy-link", t("blockHandle:menu.copyLinkToBlock"),
      onCopyLink, { "data-copy-block-link": true }, keysFor("copyBlockLink"));
    if (onCopyLinks && many) add("copy-links", t("blockHandle:menu.copyAllLinks"), onCopyLinks, { "data-copy-all-links": true });
    // Several led by a database duplicate as a database's menu does, "복제 ›"; led by another block, "복제" alone (blockMenuSeveral).
    if (many && several?.duplicateKinds) child("duplicate", t("blockHandle:menu.duplicate"));
    else add("duplicate", t("blockHandle:menu.duplicate"), onDuplicate, undefined, keysFor("duplicateBlock"));
    if (onDuplicateWithoutContent && !many) add("duplicate-empty", t("blockHandle:menu.duplicateWithoutContent"), onDuplicateWithoutContent, { "data-duplicate-without-content": true });
    add("move", t("blockHandle:menu.moveTo"), onMove, undefined, keysFor("moveBlock"));
    add("delete", deleteTitle, onDelete, { className: `${styles.menuItem} ${styles.menuItemDanger}` }, deleteHint);
    if (onComment && !many && shape.comment) add("comment", t("blockHandle:menu.comment"), onComment, { "data-block-comment": true }, keysFor("addComment"));
    if (onSuggest && shape.suggest) add("suggest", t("blockHandle:menu.suggestEdits"), onSuggest, { "data-block-suggest": true }, keysFor("suggestEdits"));
    presentHere();
    if (onTurnDatabase && !many) add("turn-database", t(onTurnDatabase.into === "page" ? "blockHandle:menu.turnIntoPage" : "blockHandle:menu.turnIntoInline"),
      () => void turnDatabase(), { "data-turn-database": onTurnDatabase.into });
    head = kindHead;
  } else if (panel === "turnInline" && leftovers && onTurnDatabase) {
    back(t("blockHandle:turnInline.title"));
    add("confirm-inline", t("blockHandle:turnInline.confirm"), onTurnDatabase.run, { "data-turn-inline-confirm-action": true });
  }
  // "옮기기", whichever block's menu holds it, says beside it why it is dimmed (useBlockMoveTip; BlockActionMenu dims it).
  const tips: Partial<Record<BlockMenuRowName, DimmedRowTip>> = { move: props.moveTip, delete: props.deleteTip };
  for (const action of actions) if (tips[action.id]) action.attributes = { ...action.attributes, ...tips[action.id] };
  return head ? blockMenuInOrder(actions, head) : actions;
}
