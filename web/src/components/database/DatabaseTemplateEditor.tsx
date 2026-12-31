import { type ComponentProps, Suspense, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { createPortal } from "react-dom";
import type { GraphProperty } from "@/contentGraph";
import type { DatabaseToolbarTemplateMetadataWire, DatabaseToolbarTemplateRepeatWire } from "@/databaseToolbarConfigWire.generated";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { readDatabaseRowPage, setDatabaseRowPageFavorite, setDatabaseRowPageLockForMe,
  setDatabaseRowPagePresentation } from "@/databaseRowPageApi";
import { PageIconGlyph, type PageIconSource } from "@/components/page/PageIcon";
import type { Page, PropertyType, TextSpan } from "@/lib/types";
import { copyText } from "@/lib/copyText";
import { createPageAnalyticsPanelService } from "@/lib/pageAnalyticsPanelService";
import { keepRowPage, rowPageInPlaceOf } from "@/lib/keptRowPage";
import { lazyScreen } from "@/lib/lazyScreen";
import { requestPageLayoutBuilder } from "@/lib/databasePageLayout";
import { lockForMeShownFirstIn } from "@/lib/lockForMeShownFirst";
import { rowLockShownFirstIn, withRowLockPressed } from "@/lib/rowPageLockShownFirst";
import { useRowPageReadAgain } from "./useRowPageReadAgain";
import { sendRowLock } from "@/lib/rowValuesKept";
import { requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { usePathname } from "@/lib/router";
import { serverUrl } from "@/lib/serverOrigin";
import { readUntilServerAnswers } from "@/lib/serverReach";
import type { Session } from "@/types";
import { useProductToast } from "@/lib/productToast";
import { sendTemplateDraftNow } from "@/lib/templateDraftSend";
import { templateMadeHere, templateTitleAskedAtPress } from "@/lib/templatesMadeHere";
import { useRowTemplateChangedHere } from "@/lib/rowTemplateHere";
import { keptIconPicture } from "../teamspace/KeptIconGlyph";
import { RowPageCommentsPanels } from "./RowPageCommentsPanels";
import { PageAnalyticsObserver } from "../page/PageAnalyticsObserver";
import { openWholeWithUpdates } from "../page/usePageSidePanel";
import { useOpenedDiscussions } from "../comments/openedDiscussions";
import type { PagePresentationChange } from "../page/pagePresentation";
import { storedCustomEmojiIcon, storedIconPresentation } from "../page/nativeIcons";
import { rowPageActionsAnchor, type RowPageMenuExtras } from "./DatabaseRowMenu";
import { TemplatePageMenu } from "./TemplatePageMenu";
import { RowPageWhileReading } from "./rowPageWhileReading";
import { TemplateEditingBanner } from "./TemplateEditingBanner";
import { useTemplatePageScrolledPastOptions } from "./templatePagePhoneScroll";
import { ROW_PAGE_READING } from "@/lib/rowPageHandoff";
import { DatabasePropertySettingsContext } from "./databasePropertySettings";
import { templatePageProperties, useDatabaseTemplateCells, type DatabaseTemplatePropertyCells } from "./DatabaseTemplateProperties";
import { openTemplateWhole, showTemplateWindowMode, templateAddress, templateWindowMode, type TemplateWindowMode } from "./useTemplateAddress";
import { newRowPageProperty, writeNewRowPageProperty } from "./rowPagePropertyAdd";
import { rowPagePresentationInput } from "./RowPageHeader";
import { FILTER_PAGE_CHIP_ICON, FilterThisPageContext, type FilterThisPage } from "./filterThisPage";
import { PageLayoutTabHolderContext } from "./pageLayoutTabEnvironment";
import { OpenDatabasePagesContext } from "./databaseRowOpeners";
import { TemplateWindowContext, type TemplateWindow } from "./templateWindow";
import { useRowPageDockedPanel } from "./useRowPageDockedPanel";
import { useTemplateDraft } from "./useTemplateDraft";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { useNamedPage } from "@/lib/pageNames";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

/**
 * What a template keeps for a picked icon. Its icon is one bare value, read
 * by its form (storedIconType; the server's databaseTemplateRowIcon), so a
 * picture is kept as its address — an uploaded one as its workspace file's,
 * as a teamspace's is (keptIconPicture) — and a workspace emoji as
 * "custom_emoji:<id>", which its page and a page made from it show as the
 * emoji.
 */
function templateIconOf(change: PagePresentationChange) {
  if (change.iconType === "image") return keptIconPicture(change.icon ?? "");
  if (change.iconType === "custom_emoji" && change.icon) return storedCustomEmojiIcon(change.icon);
  return change.icon ?? "";
}

/**
 * A template's page as its menu holds it, its body still to be read: its
 * page opens on the press with this, to read only until the read comes
 * (rowPageWhileReading.tsx). Read first, it opened only once the server had
 * answered — a new template's, once the server had made it too. One made
 * here (`made`, its maker and its database's page) is its maker's to write
 * from its first frame, its body empty, as a row made here is
 * (rowPageMadeHere): drawn to read only, the name typed right after "새
 * 템플릿" went nowhere until the server had made it and its read came.
 */
function templateWhileReading(template: DatabaseToolbarTemplateMetadataWire, properties: readonly GraphProperty[],
  workspaceId: string, made?: { maker: string; pageId: string }): DatabaseRowPageSnapshot {
  const dataSourceId = properties.find((property) => property.type === "title")?.dataSourceId ?? "";
  const { icon, iconType } = storedIconPresentation(template.icon);
  return {
    snapshotIdentity: `${made ? "made-here:" : ROW_PAGE_READING}${template.id}`, containerSnapshotRevision: 0, bodySnapshotRevision: 0,
    row: {
      id: template.id, containerPageId: made?.pageId ?? "", dataSourceId, subitemParentId: null, position: template.position, values: {},
      icon: icon ?? "", iconType: (iconType ?? "none") as DatabaseRowPageSnapshot["row"]["iconType"],
      cover: "", coverPosition: 50, font: "default", smallText: false, fullWidth: false, tableOfContentsDisplay: "default",
      favorite: false, locked: false, unlockedForMe: false, archivedAt: "", archivedBy: "",
      trashedAt: template.deleted ? template.updatedAt : "", trashedBy: "",
      createdAt: template.updatedAt, createdBy: made?.maker ?? "", updatedAt: template.updatedAt, lastEditedBy: made?.maker ?? "", authorityRevision: 0,
    },
    body: [], nextCursor: null, hasMore: false,
    properties: properties.filter((property) => property.dataSourceId === dataSourceId)
      .map(({ id, name, type, config, position, access }) => ({ id, name, type, config: config ?? {}, position, ...(access ? { access } : {}) })),
    accessRole: made ? "edit" : "view", workspaceId, ...(made ? { template: true } : {}),
  };
}

const PageAnalyticsPanel = lazyScreen(() => (
  import("../PageAnalyticsPanel").then(({ PageAnalyticsPanel: Panel }) => ({ default: Panel }))
));

/**
 * A database template opened for editing: a page — the row page window
 * over the database (templates are the database's hidden pages) — under a
 * band naming the database with the template's "복제 주기", its title, look
 * and body a page's, its property values the template's own ("오늘", "나"
 * when duplicated). It saves as it goes and has no "저장": a title or
 * value is kept as it is written, as any edit is (templateDraftSend.ts),
 * however the editor is left.
 */
export function DatabaseTemplateEditor({
  session,
  template,
  databaseTitle,
  databaseIcon,
  databasePlace,
  properties,
  propertyCells,
  writable,
  workspaceId,
  pageId,
  dataSourceId,
  onClose,
  onSetRepeat,
  onCommitProperties,
  onDuplicate,
  onDelete,
  onBodyContentChange,
  onRestore,
  onDeleteForever,
  focusTitle,
  whole,
  pathDatabase,
}: {
  session: Session | null;
  template: DatabaseToolbarTemplateMetadataWire;
  /** The database the template belongs to, which the banner names. */
  databaseTitle: string;
  /** The database's icon, of any kind, beside its name in the banner; its
   * database glyph and an underlined name without one. */
  databaseIcon?: ComponentProps<typeof PageIconGlyph>["page"];
  /** Where the banner's name goes: shown here (`show`) where the template's window stands over the database. */
  databasePlace: { href: string; here: boolean };
  /** The database's properties, whose values the template holds. */
  properties: readonly GraphProperty[];
  propertyCells: DatabaseTemplatePropertyCells;
  writable: boolean;
  workspaceId: string;
  /** The page holding the database, and its data source, whose settings keep the template. */
  pageId: string;
  dataSourceId: string;
  onClose(): void;
  onSetRepeat(repeat: DatabaseToolbarTemplateRepeatWire | null): void;
  /**
   * Saves the database's properties, as its pages' property editing does; none where the reader may not change them.
   * Its "속성 추가" and layout builder come from it here, in one place, so every way a template opens — its
   * database's templates menu, an empty database page's "템플릿을 생성하세요" where no view of it shows
   * (StandaloneRowTemplates), its address, the trash — shows the same property rows.
   */
  onCommitProperties: ((properties: readonly GraphProperty[]) => unknown) | undefined;
  /** Its page menu's "복제" and "휴지통으로 이동", the template's duplicate and delete. */
  onDuplicate?(): void;
  onDelete?(): void;
  /** Whether its body holds a block, as it changes, for its icon in the menu. */
  onBodyContentChange?(hasContent: boolean): void;
  /** A deleted template's trash banner: "페이지 복원" and "영구 삭제하기". */
  onRestore?(): Promise<boolean>;
  onDeleteForever?(): Promise<boolean>;
  /** A template just made opens with the caret in its title. */
  focusTitle?: boolean;
  /** Opened at its own address, whole (StandaloneRowTemplates), its path naming its database there. */
  whole?: boolean;
  pathDatabase?: ComponentProps<typeof RowPageWhileReading>["pathDatabase"];
}) {
  const { t } = useTranslation(["databaseView", "rowMenu"]);
  const { notify } = useProductToast();
  const [read, setSnapshot] = useState<DatabaseRowPageSnapshot | null>(null);
  // Shown on the press as the template holds it, until its page is read; one made here, its maker's to write.
  const maker = session && templateMadeHere(template.id) ? session.user.id : undefined;
  const shownFirst = useMemo(() => read?.row.id === template.id ? null
    : templateWhileReading(template, properties, workspaceId, maker ? { maker, pageId } : undefined),
  // eslint-disable-next-line react-hooks/exhaustive-deps
  [read?.row.id, template.id, template.icon, template.deleted, properties, workspaceId, maker, pageId]);
  const snapshot = shownFirst ?? read;
  const reading = shownFirst?.snapshotIdentity.startsWith(ROW_PAGE_READING) ? shownFirst : null;
  // Its row page takes the caret in its title when it opens: asked at the press
  // that made it (openTemplateAtItsTitle), before the page is drawn, else here.
  useEffect(() => {
    if (focusTitle && !templateTitleAskedAtPress(template.id)) requestPageTitleFocus(template.id);
  }, [focusTitle, template.id]);
  // A deleted template opens from the trash as a trashed page does: to read,
  // restore or delete for good.
  const editable = writable && !snapshot?.row.trashedAt;
  // What its person writes in it, kept and sent as it is written (useTemplateDraft.ts).
  const { draft, setDraft, draftNow, keepNow } = useTemplateDraft({ session, template, editable, pageId, dataSourceId,
    onRefused: () => notify(t("databaseView:toast.couldntSaveChanges"), "error") });
  // "속성 추가" adds one to its database after its last, as a database page's does (rowPagePropertyAdd.ts).
  const addProperty = editable && onCommitProperties ? (type: PropertyType, name?: string, icon?: string) =>
    writeNewRowPageProperty(newRowPageProperty(type, dataSourceId, properties, name, icon), onCommitProperties) : undefined;
  // Its comments, as a database page's (comment_policy.go takes a template's).
  const discussions = useOpenedDiscussions();
  // Its window opens as the address names it, beside or in the middle; ⤢ and its view menu's "전체 페이지 보기" open it whole at its
  // own address (useTemplateAddress), where it opens whole (`whole`), and "새로운 탭" there in a new tab. A touch screen opens it
  // full, a phone's as a tablet's, however it was opened, under its phone band
  // (TemplateEditingBanner).
  const { touch, phone } = useSidebarLayout(true);
  const [mode, setMode] = useState<TemplateWindowMode>(() => whole || touch ? "full" : templateWindowMode(template.id));
  const changeMode = (next: TemplateWindowMode | "new_tab") => {
    if (next === "new_tab") window.open(templateAddress(template.id), "_blank", "noopener,noreferrer");
    else if (next !== "full") { setMode(next); showTemplateWindowMode(template.id, next); } else if (whole || touch) setMode("full");
    else openTemplateWhole(draftNow.current);
  };
  // Its "…", a page's menu, with what a template's page does so far.
  const [actions, setActions] = useState<{ anchor: { x: number; y: number }; extras: RowPageMenuExtras } | null>(null);
  // Its updates and analytics, as a database page's (row_page_analytics.go takes a template's), from its "…" and its bar's last edit time.
  const [analyticsOpen, setAnalyticsOpen] = useState(false);
  const analyticsService = useMemo(() => (session ? createPageAnalyticsPanelService(session) : null), [session]);
  // Open full, it docks its "모든 토론" or its updates beside it as a database page does, the one opened last, kept open over its
  // visits until closed there; in its window either opens it full with that one docked (openWholeWith).
  const sidePanel = useRowPageDockedPanel({ rowId: template.id, whole: mode === "full", read: Boolean(read), keep: true,
    updates: { open: analyticsOpen, show: analyticsService ? () => setAnalyticsOpen(true) : undefined, close: () => setAnalyticsOpen(false) },
    all: { open: Boolean(discussions.all), show: () => discussions.open({ pageId: template.id, all: true }), close: discussions.closeAll } }), analyticsDocked = sidePanel.docked;
  const setProperty = useCallback((propertyId: string, value: unknown, spans?: TextSpan[]) => setDraft((current) => {
    const next = { ...current.properties };
    const nextSpans = { ...current.propertySpans };
    if (value === null) delete next[propertyId];
    else next[propertyId] = value;
    // A text value keeps the formatting it was written with, and a value
    // without formatting keeps none.
    if (value !== null && spans?.length) nextSpans[propertyId] = spans;
    else delete nextSpans[propertyId];
    return { ...current, properties: next, propertySpans: nextSpans };
  }), []);
  // Its values on its page wherever the page shows them — a wiki's line over
  // the title, a layout's pinned ones — edit the template's own.
  const spans = useMemo(() => (draft.propertySpans ?? {}) as Record<string, TextSpan[]>, [draft.propertySpans]);
  const templateCells = useDatabaseTemplateCells({ templateId: template.id, workspaceId, title: draft.title, properties,
    values: draft.properties, spans, cells: propertyCells, readOnly: !editable, onChange: setProperty });
  // Its page shows its title and the properties it takes a value for.
  const pageProperties = useMemo(() => templatePageProperties(properties), [properties]);

  // Changed here, wherever it is open, it isn't copied into new rows from what was read of it before (rowTemplateHere.ts).
  useRowTemplateChangedHere(session, template.id);
  // The template's page as the row page window reads one (database_template_row_page.go), kept on this device as a
  // row's is (keptRowPage.ts): with the server away its copy shows, to write too, and it is read once the server answers.
  useEffect(() => {
    if (!session) return;
    const controller = new AbortController();
    const stop = readUntilServerAnswers(() => readDatabaseRowPage(session, template.id, { signal: controller.signal }).catch(async (error: unknown) => {
      const kept = await rowPageInPlaceOf(session, template.id, error);
      if (kept && !controller.signal.aborted) setSnapshot((current) => current?.row.id === template.id ? current : kept);
      throw error;
    }), (snapshot) => { keepRowPage(session, snapshot); setSnapshot(snapshot); });
    return () => { stop(); controller.abort(); };
  }, [session, template.id]);

  // Read again as an open database page is (useRowPageReadAgain): its lock or look changed elsewhere, or a change of it
  // kept here refused — a lock pressed with the server away that a later one elsewhere overtook showed as pressed.
  const readAgain = useCallback(async () => {
    if (session) setSnapshot(withRowLockPressed(await readDatabaseRowPage(session, template.id)));
  }, [session, template.id]);
  useRowPageReadAgain(template.id, () => void readAgain().catch(() => undefined), () => false);

  // A template is a page, which keeps what was written however it is left:
  // what it holds was kept as it was written, and goes now.
  const close = () => {
    if (session) sendTemplateDraftNow(session, template.id);
    onClose();
  };
  // Going elsewhere — its path's pages, back — leaves it, as leaving a page does.
  const pathname = usePathname();
  const openedAt = useRef(pathname), latestClose = useRef(close);
  latestClose.current = close;
  useEffect(() => {
    if (pathname !== openedAt.current) latestClose.current();
  }, [pathname]);

  // A view in its body names the template itself first among its database's pages, by its name and icon: each page
  // made from it then reads as its own (database_template_linked_views.go).
  const shownIcon = snapshot && draft.icon === snapshot.row.icon ? { icon: snapshot.row.icon, iconType: snapshot.row.iconType } : storedIconPresentation(draft.icon);
  const ownSourceId = properties.find((property) => property.type === "title")?.dataSourceId, ownName = useNamedPage({ id: template.id, title: draft.title }).title;
  // A row a view of its body makes by "this page" is its on a two-way relation's other side, as the template lists it
  // there (templateBodyRows.ts): its value takes the row as any value it is given, and each page made from it the row.
  // It is kept at once too: the row's page opens in the window's place as it is made (templateWindow.ts), and the window
  // gone before it drew the row, its value would go unkept.
  const takeRow = useCallback((propertyId: string, rowId: string) => {
    if (!properties.some((property) => property.id === propertyId && property.dataSourceId === dataSourceId && property.type === "relation")) return;
    const taken = (current: typeof draft) => {
      const held = Array.isArray(current.properties?.[propertyId]) ? current.properties[propertyId] as unknown[] : [];
      return held.includes(rowId) ? current : { ...current, properties: { ...current.properties, [propertyId]: [...held, rowId] } };
    };
    keepNow(taken);
  }, [dataSourceId, keepNow, properties]);
  // A row a view of its body opens beside or over the page closes it, as its ✕ does (templateWindow.ts).
  const windowShown = useMemo<TemplateWindow>(() => ({ leave: () => latestClose.current() }), []);
  const thisPage = useMemo<FilterThisPage | null>(() => ownSourceId ? {
    rowId: template.id, dataSourceId: ownSourceId, name: ownName.trim() || untitledPageDisplayTitle("page"), template: true,
    icon: <PageIconGlyph emojiBox={20} page={{ ...shownIcon, workspaceId, kind: "page" }} size={20} />,
    chipIcon: <PageIconGlyph page={{ ...shownIcon, workspaceId, kind: "page" }} size={FILTER_PAGE_CHIP_ICON} emojiBox={16} />,
    takeRow: editable ? takeRow : undefined,
  } : null, [editable, ownName, ownSourceId, shownIcon.icon, shownIcon.iconType, takeRow, template.id, workspaceId]);
  // The views in its body are inside its window: they don't open it, nor any template, from the address (useTemplateAddress).
  const above = useContext(OpenDatabasePagesContext), openedPages = useMemo(() => [...above, template.id], [above, template.id]);
  const holderPageId = snapshot?.row.containerPageId;
  const tabHolder = useMemo(() => session && holderPageId ? { session, pageId: holderPageId, workspaceId } : null,
    [holderPageId, session, workspaceId]);
  useTemplatePageScrolledPastOptions(template.id, mode === "full" && phone && Boolean(snapshot), read);
  if (!session || !snapshot) return null;
  // The icon is the template's own, kept with its other changes; the cover
  // and style are its page's, set at once.
  const changeLook = async (change: PagePresentationChange) => {
    if (change.icon !== undefined) {
      const icon = templateIconOf(change);
      setDraft((current) => ({ ...current, icon }));
    }
    const { icon: _icon, iconType: _iconType, ...look } = rowPagePresentationInput(change);
    if (!Object.keys(look).length) return true;
    try {
      await setDatabaseRowPagePresentation(session, template.id, { ...look, expectedAuthorityRevision: snapshot.row.authorityRevision });
      setSnapshot(await readDatabaseRowPage(session, template.id));
      return true;
    } catch {
      return false;
    }
  };
  // Its page's lock, as a database page's: for everyone, or undone for oneself; only a refusal says it failed. One kept
  // on this device for the server is no failure: the page is read once the server has it (readsAgain), or as one refused.
  const changeLock = async (change: () => Promise<unknown>, failed: string, readsAgain = false) => {
    try {
      await change();
    } catch (error) {
      notify(heldRefusalReason(error) || failed, "error");
    }
    if (!readsAgain) await readAgain().catch(() => undefined);
  };
  const lock = editable ? {
    locked: snapshot.row.locked, unlockedForMe: snapshot.row.unlockedForMe,
    // For everyone too, it shows at the press (rowPageLockShownFirst.ts).
    onLock: (locked: boolean) => void changeLock(() => rowLockShownFirstIn(setSnapshot, snapshot, locked, session.user.id,
      () => sendRowLock(session, template.id, locked, snapshot.row.containerPageId), readAgain),
    t("rowMenu:toast.couldntChangePageLock"), true),
    // Undone for oneself, it shows at the press (lockForMeShownFirst.ts).
    onLockForMe: (unlocked: boolean) => void changeLock(() => lockForMeShownFirstIn(setSnapshot, template.id, unlocked,
      (input) => setDatabaseRowPageLockForMe(session, template.id, input)), t("rowMenu:toast.couldntChangeLockForMe")),
  } : undefined;
  const titleProperty = properties.find((property) => property.type === "title");
  // Its page keeps a workspace emoji by its ID beside its kind, as the server's databaseTemplateRowIcon gives it.
  const look = draft.icon === snapshot.row.icon ? { icon: snapshot.row.icon, iconType: snapshot.row.iconType }
    : storedIconPresentation(draft.icon);
  // Untitled, it goes by the name it was made with, as its database's menus name it. Its values are the
  // template's own, which its page lays out as its database's pages are — pinned, in sections, hidden.
  const shown: DatabaseRowPageSnapshot = { ...snapshot, untitledName: draft.name, row: { ...snapshot.row, ...look,
    values: { ...templateCells.values, ...(titleProperty ? { [titleProperty.id]: { type: "title", value: draft.title } } : {}) } } };
  // Its times and people are the template's own, as its page shows them.
  const { createdAt, createdBy, updatedAt, lastEditedBy } = snapshot.row;
  const valueRow: Page = { ...templateCells.row, title: draft.title, icon: snapshot.row.icon, iconType: "none", createdAt, createdBy, updatedAt, lastEditedBy };
  const page = (<>
    <RowPageWhileReading mode={mode} onOpenMode={changeMode} properties={pageProperties} snapshot={shown} propertyValueContext={propertyCells.valueContext}
      sidePanelShown={analyticsDocked} pathDatabase={pathDatabase}
      valueRow={valueRow} editableRow={editable ? valueRow : undefined} titleCommitOn="input"
      propertyCellEnvironment={templateCells.environment}
      onRichTextChange={editable ? (property, value, textSpans) => {
        if (property.type === "title") setDraft((current) => ({ ...current, title: value }));
        else setProperty(property.id, value === "" ? null : value, textSpans);
      } : undefined}
      onPresentationChange={editable ? changeLook : undefined} onAddProperty={addProperty} onBodyContentChange={onBodyContentChange}
      // The builder opens over the template's window, which stays under it: "취소" and "모든 페이지에 적용" go back to the
      // template, as a row page's do (useDatabasePageLayoutBuilder).
      onCustomizeLayout={addProperty ? () => {
        requestPageLayoutBuilder({ pageId: snapshot.row.containerPageId, dataSourceId: snapshot.row.dataSourceId, rowId: template.id,
          preview: { ...valueRow, ...look, hasContent: snapshot.body.length > 0 } });
      } : undefined}
      onOpenComments={(detail) => discussions.open(detail)}
      onOpenActions={(trigger, extras) => setActions({ anchor: rowPageActionsAnchor(trigger), extras })}
      topBar={{ lock, onOpenUpdates: analyticsService ? () => setAnalyticsOpen(true) : undefined, onClosePanel: sidePanel.onClosePanel, discussionsDocked: sidePanel.discussionsDocked,
        // ☆ keeps the template's page among favorites; the library opens it over its database.
        onFavorite: (favorite) => void setDatabaseRowPageFavorite(session, template.id,
          { favorite, expectedAuthorityRevision: snapshot.row.authorityRevision })
          .then(() => readDatabaseRowPage(session, template.id)).then(setSnapshot)
          .catch((error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error")),
        onChangeMode: changeMode, onCopyLink: () => void copyText(serverUrl(templateAddress(template.id))).then((copied) =>
        notify(copied ? t("rowMenu:toast.copiedLink") : t("rowMenu:toast.couldntCopyLink"), copied ? "success" : "error")) }}
      onClose={close} containerTitle={databaseTitle}
      session={session} workspaceId={workspaceId} bodyReadOnly={!editable} currentUserId={session.user.id}
      onRestore={writable && snapshot.row.trashedAt && onRestore ? async () => {
        const restored = await onRestore();
        if (restored) setSnapshot(await readDatabaseRowPage(session, template.id));
        return restored;
      } : undefined}
      onDeleteForever={writable && snapshot.row.trashedAt && onDeleteForever ? async () => {
        const deleted = await onDeleteForever();
        if (deleted) onClose();
        return deleted;
      } : undefined}
      // A template in the trash keeps its repeat button.
      banner={<TemplateEditingBanner databaseTitle={databaseTitle} databaseIcon={databaseIcon} viewing={!writable}
        databasePlace={{ href: databasePlace.href, ...(databasePlace.here ? { show: close } : {}) }}
        repeat={writable ? { template, onSave: onSetRepeat } : undefined} />}
      template />
    {actions ? (
      <TemplatePageMenu session={session} snapshot={shown} title={draft.title} anchor={actions.anchor} extras={actions.extras}
        readOnly={!editable} lock={lock} onClose={() => setActions(null)}
        onCopyLink={async () => {
          const copied = await copyText(serverUrl(templateAddress(template.id)));
          notify(copied ? t("rowMenu:toast.copiedLink") : t("rowMenu:toast.couldntCopyLink"), copied ? "success" : "error");
          setActions(null);
        }}
        onDuplicate={editable && onDuplicate ? async () => { onDuplicate(); setActions(null); } : undefined}
        onTrash={editable && onDelete ? async () => { setActions(null); onDelete(); } : undefined}
        onAnalytics={analyticsService ? () => {
          const whole = actions.extras.openWhole;
          setActions(null);
          if (whole) openWholeWithUpdates(template.id, whole); else setAnalyticsOpen(true);
        } : undefined} />
    ) : null}
    {reading ? null : <PageAnalyticsObserver input={{ kind: "member", workspaceId, pageId: snapshot.row.containerPageId, rowId: template.id, inTrash: Boolean(snapshot.row.trashedAt) }} />}
    {analyticsOpen && analyticsService ? (
      <Suspense fallback={null}>
        <PageAnalyticsPanel initialTab="updates" docked={analyticsDocked} pageId={snapshot.row.containerPageId} rowId={template.id} workspaceId={workspaceId}
          service={analyticsService} onClose={() => setAnalyticsOpen(false)}
          updates={{ pageTitle: draft.title, path: databaseTitle, pathLinks: [{ id: snapshot.row.containerPageId, title: databaseTitle }], session,
            titleLabel: properties.find((property) => property.type === "title")?.name, properties }} />
      </Suspense>
    ) : null}
    <RowPageCommentsPanels discussions={discussions} pageId={snapshot.row.containerPageId} rowId={template.id}
      docked={sidePanel.discussionsDocked} workspaceId={workspaceId} session={session} canEditPage={editable} canComment={snapshot.accessRole !== "view" && !snapshot.row.trashedAt}
      onStatus={(message) => notify(message, "error")} />
  </>);
  // Its layout's tabs show their views as a database page's do, read from the page holding its database where
  // no view around gives them theirs — a template opened from the database's "새로 만들기" — with filter, sort,
  // search, "새로 만들기" and an empty view's "필터 편집하기 · + 새 페이지".
  // A status's picker in it ends without "속성 편집", as a row page's: only the view's cells open the view's settings.
  const own = <DatabasePropertySettingsContext.Provider value={null}><OpenDatabasePagesContext.Provider value={openedPages}><PageLayoutTabHolderContext.Provider value={tabHolder}>
    <FilterThisPageContext.Provider value={thisPage}><TemplateWindowContext.Provider value={windowShown}>{page}</TemplateWindowContext.Provider></FilterThisPageContext.Provider>
  </PageLayoutTabHolderContext.Provider></OpenDatabasePagesContext.Provider></DatabasePropertySettingsContext.Provider>;
  return typeof document === "undefined" ? own : createPortal(own, document.body);
}

/**
 * The database's own icon in its templates' band: a full-page database's
 * page's, else its source's — never the page holding an inline database.
 * Unread yet, none: the plain mark.
 */
export function templateBandDatabaseIcon(holder: PageIconSource | undefined,
  source: { icon?: string | null; iconType?: string | null } | undefined, workspaceId?: string): PageIconSource | undefined {
  if (holder?.kind === "database") return holder;
  return source ? { icon: source.icon ?? "", iconType: source.iconType ?? "none", workspaceId } : undefined;
}
