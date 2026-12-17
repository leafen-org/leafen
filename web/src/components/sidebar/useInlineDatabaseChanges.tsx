import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { blockInPlace, type GraphBlock, type GraphDataSource, type GraphDataSourceWrite, type GraphOperation } from "@/contentGraph";
import type { GraphDataSourceIconType } from "@/contentGraphWire.generated";
import type { PagePresentationChange } from "@/components/page/pagePresentation";
import { noteSavedChange, renameStep } from "@/components/editor/pageChangeSteps";
import { databaseSourceTitleLinked, untitledDatabaseSourcesName, type DatabaseSourceTitle } from "@/components/editor/databaseTitles";
import { useProductPages } from "@/components/product/productPagesContext";
import { TableIcon } from "@/icons/leafen";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { inlineDatabaseName, linkedDatabasePresentation, writtenBlockName, writtenInlineDatabaseName } from "@/lib/inlineDatabaseFullPage";
import { databaseNamingSourceIds, databaseViewBlock } from "@/lib/nativeDataSourceManagement";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { dropTypedName, typeSourceName } from "@/lib/pageNames";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { useOptionalProductToast } from "@/lib/productToast";
import { databaseHeadOf, renameShowing, showDatabaseHead, useShownDatabaseHead, type DatabaseHead, type ShownChange } from "@/lib/renameShownAtPress";
import { sameTitle } from "@/lib/titleMerge";
import { graphNameKept } from "@/lib/typedGraphChanges";
import type { TextSpan } from "@/lib/types";
import type { Session } from "@/types";
import type { DatabaseFavoriteProjection } from "@/workspaceMembershipWire.generated";
import type { MovePopoverAnchor } from "@/components/movePopoverPlacement";
import { BlockMoveToDialog } from "@/components/editor/BlockMoveToDialog";
import { upsertBootstrapPage } from "@/lib/bootstrapPageProjection";
import { useHolderGraph } from "./sidebarHolderGraph";
import { databaseArchiveOperations, duplicateSidebarDatabase, trashSidebarDatabase } from "./sidebarDatabaseBlock";
import { useDatabasesMove } from "./useDatabasesMove";

/** An inline database as a list draws its row: the workspace's projection, with its sources' names while it has none of its own. */
export type InlineDatabaseRowData = DatabaseFavoriteProjection & { sourceTitles?: readonly DatabaseSourceTitle[] };

/** A database's name with its spans. */
type Name = { title: string; titleSpans?: GraphDataSource["titleSpans"] };

/** A linked view's block with the name of its own given, none for an empty one (setLinkedPresentation's way). */
function linkedNameContent(block: GraphBlock, name: Name) {
  const content: Record<string, unknown> = { ...block.content };
  const written = writtenBlockName(name.title, name.titleSpans as TextSpan[] | undefined,
    { title: linkedDatabasePresentation(block).title, spans: block.content.linkedTitleSpans });
  delete content.linkedTitle;
  delete content.linkedTitleSpans;
  if (written.title) content.linkedTitle = written.title;
  if (written.spans) content.linkedTitleSpans = written.spans;
  return content as GraphBlock["content"];
}

/** An icon given, "none" taking it away. */
type Icon = { icon: string; iconType: GraphDataSourceIconType };

/** A linked view's block with the icon of its own given, none for "none" (setLinkedPresentation's way). */
function linkedIconContent(block: GraphBlock, next: Icon) {
  const content: Record<string, unknown> = { ...block.content };
  delete content.linkedIcon;
  delete content.linkedIconType;
  if (next.iconType !== "none" && next.icon) Object.assign(content, { linkedIcon: next.icon, linkedIconType: next.iconType });
  return content as GraphBlock["content"];
}

/** A name or icon given, as the head a sidebar row draws. */
function headChange(change: Partial<GraphDataSource>): Partial<DatabaseHead> {
  return {
    ...(change.title !== undefined ? { title: change.title, titleSpans: change.titleSpans as TextSpan[] | undefined } : {}),
    ...(change.iconType !== undefined ? { icon: change.icon ?? "", iconType: change.iconType } : {}),
  };
}

function sameName(a: Name, b: Name) {
  return sameTitle({ title: a.title, spans: a.titleSpans as TextSpan[] | undefined }, { title: b.title, spans: b.titleSpans as TextSpan[] | undefined });
}

// A database written from here names the fields it changes alone, its name
// only when it is one of them, the rest staying as stored (withDataSourceChange).
function sourceWritten(source: GraphDataSource): GraphDataSourceWrite {
  return { id: source.id, ...(source.pageId ? { pageId: source.pageId } : {}) };
}

/**
 * What a database a page's body holds takes from a list's row of it — a
 * sidebar row's menu (SidebarFavoriteDatabaseRow) and the library's
 * (LibrarySelectionBar) alike: its name and icon as the row draws them, and
 * renaming it, giving it an icon, archiving it, copying it and sending it to
 * the trash. Its page is read, without its databases' rows, once `wanted`
 * or while its rename popover is open, and again after each change made
 * here. Its name and icon are the workspace's list's (the server's, read
 * again as they change anywhere), a rename's shown over them from the press
 * until the list holds the server's answer (lib/renameShownAtPress.ts); a
 * rename and an icon given are steps of the ⌘Z of the page holding it.
 */
export function useInlineDatabaseChanges(session: Session, database: InlineDatabaseRowData, wanted: boolean) {
  const productPages = useProductPages();
  const { t } = useTranslation(["blockItem", "pageArchive", "databaseView"]);
  const toast = useOptionalProductToast();
  // Where the rename popover opens, while it is open.
  const [renaming, setRenaming] = useState<{ top: number; left: number } | null>(null);
  // The page is read again after each change made here.
  const [revision, setRevision] = useState(0);
  const store = useOpenPageGraphStore();
  // Its views, name and menu need no row of its page's databases.
  const holder = useHolderGraph(session, database.pageId, wanted || renaming !== null, revision, false);
  const graph = holder.status === "ready" ? holder.graph : null;
  const block = graph?.blocks.find((candidate) => candidate.id === database.containerId && candidate.type === "inline_database");
  const source = graph?.dataSources.find((candidate) => candidate.id === block?.content.dataSourceId);
  const editable = holder.status === "ready" && holder.canEdit && !!block && block.content.locked !== true;
  // One of several sources — its own and those it links — goes by its own
  // name, kept on its block, its sources' names standing in while it has
  // none (inlineDatabaseName).
  const ownSources = graph && block ? databaseNamingSourceIds(block).flatMap((id) => graph.dataSources.filter((candidate) => candidate.id === id)) : [];
  const ownName = block && ownSources.length > 1 ? inlineDatabaseName(block, ownSources) : null;
  const listedItem = productPages?.inlineDatabases?.find((item) => item.containerId === database.containerId);
  const sourceTitles = database.sourceTitles ?? listedItem?.sourceTitles;
  // A linked view is renamed by a name of its own, kept on its block, its source's left as it is.
  const linkedOwn = block?.content.linkedDatabaseSource === true ? linkedDatabasePresentation(block) : null;
  const named: Name | undefined = linkedOwn ? { title: linkedOwn.title, titleSpans: linkedOwn.titleSpans as GraphDataSource["titleSpans"] } : ownName ?? source;
  // Its name, icon and archive as the workspace lists them, a change's shown over them.
  const listed: DatabaseHead = databaseHeadOf({ ...database, archived: listedItem?.archived });
  const head = useShownDatabaseHead(database.containerId, listed);
  const latestListed = useRef(listed);
  latestListed.current = listed;
  const title = head.title;
  const titleSpans = head.titleSpans as TextSpan[] | undefined;
  const icon = { icon: head.icon, iconType: head.iconType };
  const iconPage = { id: database.containerId, workspaceId: database.workspaceId, ...icon };
  // An untitled database with several sources is named by them, as its page
  // is; an untitled view block — a dashboard, a link waiting for its source —
  // "제목 없음", by its block once read, else as the server says (viewBlock).
  const viewBlock = block && graph ? databaseViewBlock(block, graph.views) : database.viewBlock;
  // A row with no icon of its own shows a table — a database's, a linked
  // view's, a dashboard's and a link's still waiting for its source alike.
  const tableIcon = <TableIcon size="small" aria-hidden="true" />;
  // A linked view goes by its source's name, "〈원본〉 보기", as the list names it (listedLinkedView).
  const linkedSources = sourceTitles?.length && sourceTitles.every(databaseSourceTitleLinked) ? sourceTitles : undefined;
  const untitled = untitledPageDisplayTitle({ kind: "database", viewBlock, sourceTitles: linkedSources });
  // A name naming a page closed to the reader says so, as a plain title does (closedMentions.ts).
  const shown = titleWithClosedMentions(title || (ownName?.placeholder ?? (sourceTitles && sourceTitles.length > 1
    ? untitledDatabaseSourcesName(sourceTitles) : untitled)), titleSpans);
  // Kept for a server out of reach, a change shows here and waits to be sent.
  const write = (operations: GraphOperation[]) =>
    sendContentGraphChange(session, database.pageId, operations).then(() => setRevision((value) => value + 1));
  const latestSource = useRef(source);
  latestSource.current = source;
  const latestBlock = useRef(block);
  latestBlock.current = block;
  // The database as the server had it when read, which a refused change goes back to.
  const settled = (): ShownChange[] => {
    const now = latestSource.current, held = latestBlock.current;
    return [
      ...(now ? [{ kind: "upsertDataSource", dataSource: { ...sourceWritten(now), title: now.title, titleSpans: now.titleSpans ?? [],
        icon: now.icon ?? "", iconType: now.iconType ?? "none" } } satisfies GraphOperation] : []),
      ...(held ? [{ kind: "upsertBlock", block: held } satisfies GraphOperation] : []),
    ];
  };
  // A change is shown at once wherever the database is drawn — this row and
  // its others in the press's frame, the open page right behind — and saved;
  // refused, it goes back (lib/renameShownAtPress.ts). A rename's popover
  // shows each key's name through its own showing, a pick or a ⌘Z step
  // through one of its own.
  const showAndWrite = (operations: GraphOperation[], change: Partial<DatabaseHead>, by = renameShowing(store, settled)) => {
    by.show(operations);
    const shownHead = showDatabaseHead(database.containerId, change, latestListed.current);
    const saving = write(operations);
    by.saving(operations, saving);
    shownHead(saving);
    return saving;
  };
  // A rename and an icon given are steps of the ⌘Z of the page holding the
  // database; a step changes
  // the database as it is then, read again.
  const renamed = useRef<ReturnType<typeof renameStep<Name>> | null>(null);
  const showing = useRef<ReturnType<typeof renameShowing> | null>(null);
  const stepSource = (change: Partial<GraphDataSource>) => async () => {
    const id = latestSource.current?.id;
    const read = await collectContentGraphStructure(session, database.pageId).catch(() => null);
    const now = read?.graph.dataSources.find((candidate) => candidate.id === id) ?? latestSource.current;
    if (!now) return false;
    await showAndWrite([{ kind: "upsertDataSource", dataSource: { ...sourceWritten(now), ...change } }], headChange(change));
    return true;
  };
  // A name goes to a linked view's block as a name of its own, to the
  // database's block while several sources name it (databaseNamingSourceIds),
  // else to its one source, the database as it is then, read again.
  const nameWritten = (name: Name, held: typeof block) => held?.content.linkedDatabaseSource === true
    ? [{ kind: "upsertBlock", block: blockInPlace({ ...held, content: linkedNameContent(held, name) }) } satisfies GraphOperation]
    : held && databaseNamingSourceIds(held).length > 1
      ? [{ kind: "upsertBlock", block: blockInPlace({ ...held, content: { ...held.content,
        pageTitleSpans: writtenInlineDatabaseName(name.title, name.titleSpans as TextSpan[] | undefined, held) } }) } satisfies GraphOperation]
      : null;
  const nameOperations = (name: Name, held: typeof block, now: GraphDataSource): GraphOperation[] =>
    nameWritten(name, held) ?? [{ kind: "upsertDataSource", dataSource: { ...sourceWritten(now), ...name } }];
  const stepName = (name: Name) => async () => {
    const read = await collectContentGraphStructure(session, database.pageId).catch(() => null);
    const held = read?.graph.blocks.find((candidate) => candidate.id === database.containerId && candidate.type === "inline_database");
    const operations = nameWritten(name, held);
    if (!operations) return stepSource(name)();
    await showAndWrite(operations, headChange(name));
    return true;
  };
  // A step shows in the database's rows at its press; what it writes waits for the database as it is then.
  const shownAtOnce = (change: Partial<GraphDataSource>, step: () => Promise<boolean>) => {
    const written = step();
    showDatabaseHead(database.containerId, headChange(change), latestListed.current)(written.then((done) => { if (!done) throw new Error("No database to write on."); }));
    return written;
  };
  const couldntSave = (error: unknown) => toast?.notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error");
  // Its copy goes right under it, and to the trash it goes asked first (sidebarDatabaseBlock.ts).
  function duplicate(withoutContent: boolean) {
    if (!block) return;
    void duplicateSidebarDatabase(session, database.pageId, block, withoutContent).then(() => productPages?.refreshPages?.(),
      () => toast?.notify(t("blockItem:database.duplicateFailed"), "error"));
  }
  /** Sends it to the trash, asked first; resolves to whether it went. */
  function trash() {
    if (!graph || !block) return Promise.resolve(false);
    return trashSidebarDatabase(session, database.pageId, graph, block.id).then((gone) => {
      if (gone) void productPages?.refreshPages?.();
      return gone;
    }, (error: unknown) => {
      couldntSave(error);
      return false;
    });
  }
  // Archived, it says so at the press with "보관 취소", as a page's archive does, the notice
  // taken back if the server refuses; its rows draw it archived from the press
  // (ArchivedRowMark), the open page's block too.
  function archive(archived: boolean) {
    if (!block) return;
    const writing = showAndWrite(databaseArchiveOperations(block, archived), { archived }), said = t("pageArchive:archivedPages");
    if (archived) toast?.notify(said, "default", { label: t("pageArchive:unarchive"), onClick: () => { void writing.then(() => archive(false), () => undefined); } });
    void writing.catch((error: unknown) => {
      if (archived) toast?.dismissMessage(said);
      couldntSave(error);
    });
  }
  // The icon picked shows at the press, here, in the popover and on the open page.
  // A linked view's icon is its own, kept on its block, its source's left as it is.
  const iconWritten = (next: Icon, held: typeof block) => held?.content.linkedDatabaseSource === true
    ? [{ kind: "upsertBlock", block: blockInPlace({ ...held, content: linkedIconContent(held, next) }) } satisfies GraphOperation]
    : null;
  const stepIcon = (next: Icon) => async () => {
    const read = await collectContentGraphStructure(session, database.pageId).catch(() => null);
    const operations = iconWritten(next, read?.graph.blocks.find((candidate) => candidate.id === database.containerId && candidate.type === "inline_database"));
    if (!operations) return stepSource(next)();
    await showAndWrite(operations, next);
    return true;
  };
  function changeIcon(change: PagePresentationChange) {
    if (!source || change.iconType === undefined) return;
    const next = { icon: change.icon ?? "", iconType: change.iconType as GraphDataSourceIconType };
    const before = { icon: icon.icon, iconType: icon.iconType };
    const operations = iconWritten(next, block) ?? [{ kind: "upsertDataSource", dataSource: { ...sourceWritten(source), ...next } }];
    const saving = showAndWrite(operations, next, showing.current ?? undefined);
    noteSavedChange(database.pageId, saving, before, next, (step) => shownAtOnce(step, stepIcon(step)));
    void saving.catch(couldntSave);
  }
  // Each key's name shows at once, saved once the typing stops (rename): its
  // one source's wherever the screen names that source (typeSourceName).
  function showName(value: string, spans?: TextSpan[]) {
    if (!source) return;
    const next: Name = { title: value, titleSpans: spans as GraphDataSource["titleSpans"] };
    showing.current?.show(nameOperations(next, block, source));
    showDatabaseHead(database.containerId, headChange(next), latestListed.current);
    if (!nameWritten(next, block)) void typeSourceName(source, value, () => undefined, [database.containerId]);
  }
  // A name renamed keeps the mentions the rename box still holds, written with it.
  function rename(value: string, spans?: TextSpan[]) {
    const next: Name = { title: value, titleSpans: spans as GraphDataSource["titleSpans"] };
    if (!source || !named || sameName(next, { title: named.title, titleSpans: named.titleSpans })) return;
    const saving = showAndWrite(nameOperations(next, block, source), headChange(next), showing.current ?? undefined).then(() => next, (error: unknown) => {
      dropTypedName(source.id);
      couldntSave(error);
      return null;
    });
    renamed.current?.saved(next, saving);
  }
  // One rename is one step, from the name before the popover opened to the last it saved.
  function startRename(at: { top: number; left: number }) {
    renamed.current = named ? renameStep(database.pageId, { title: named.title, titleSpans: named.titleSpans ?? [] }, sameName, (name) => {
      // Wherever the source is named too, as its keys showed it.
      showName(name.title, name.titleSpans as TextSpan[] | undefined);
      return shownAtOnce(name, stepName(name)).catch(() => false).then((done) => { if (!done && source) dropTypedName(source.id); return done; });
    }) : null;
    showing.current = renameShowing(store, settled);
    setRenaming(at);
  }
  function endRename() {
    setRenaming(null);
    showing.current?.end();
    showing.current = null;
    renamed.current?.close();
    renamed.current = null;
  }
  // The rename popover's own fields, its name kept on the device at each key as the change saving it writes (lib/typedGraphChanges.ts).
  const renamePopover = () => ({
    page: iconPage, iconFallback: tableIcon, title, titleSpans, untitled,
    kept: graphNameKept(`database:${database.containerId}/name`, database.pageId, (typed) => (source
      ? nameOperations({ title: typed.title, titleSpans: typed.spans as GraphDataSource["titleSpans"] }, block, source) : null)),
    onTitleChange: rename, onTitleShown: showName, onPresentationChange: editable && source ? changeIcon : undefined,
  });
  return {
    holder, graph, block, source, editable, title, titleSpans, iconPage, tableIcon, untitled, shown, renaming, archived: head.archived === true,
    viewBlock: viewBlock === true,
    duplicate, trash, archive, changeIcon, startRename, endRename, renamePopover,
  };
}

/**
 * Moving the database onto another page, from a list's row of it: it goes
 * onto a page, a database is no choice; the
 * window closes at the press and the move's notice follows (useDatabasesMove).
 */
export function InlineDatabaseMoveDialog({ database, session, anchor, onClose, onMoved, onUndo }: {
  database: Pick<InlineDatabaseRowData, "containerId" | "pageId" | "workspaceId" | "title">;
  session: Session;
  anchor: MovePopoverAnchor | null;
  onClose(): void;
  onMoved?: () => void;
  /** What the notice's "실행 취소" does besides putting it back (useDatabasesMove). */
  onUndo?: () => void;
}) {
  const productPages = useProductPages();
  const move = useDatabasesMove(session);
  if (!productPages) return null;
  return (
    <BlockMoveToDialog blockId={database.containerId} sourcePageId={database.pageId} workspaceId={database.workspaceId}
      pages={productPages.pages} session={session} anchor={anchor} databaseMoving madeHere onClose={onClose}
      onChooseDestination={(_id, _signal, destination) => move([database], destination, onUndo)} onMoved={onMoved}
      onPageChange={(page) => productPages.setData((current) => upsertBootstrapPage(current, page))}
      onStatus={productPages.onStatus} />
  );
}
