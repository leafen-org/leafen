import type { Dispatch, SetStateAction } from "react";
import type * as Y from "yjs";
import type {
  ContentGraph,
  GraphBlock,
  GraphBlockType,
  GraphDataSource,
  GraphOperation,
  GraphProperty,
  GraphValueType,
  GraphView,
  GraphViewType,
} from "@/contentGraph";
import type { BlockFillListener, LocalGraphListener } from "./localGraphChanges";
import type { BlockChangeWords } from "@/lib/blockChangesRefused";
import type { DatabaseContainerSource, DatabaseContainerPickerResponse } from "@/lib/databaseContainerPicker";
import type { NativeFormService } from "@/lib/nativeFormService";
import type { EditorDatabaseChoice } from "./editorGraphModel";
import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import type { PageDuplicationOptions } from "@/lib/pageDuplicationService";
import type { NativeBoardProductAdapter } from "@/lib/nativeBoardProductAdapter";
import type { NativeDatabaseViewProductAdapter } from "@/lib/nativeDatabaseViewProductAdapter";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import type { NativeTimelineProductAdapter } from "@/lib/nativeTimelineProductAdapter";
import type { DatabasePageLock } from "@/components/database/InlineDatabase";
import type { Page, Session } from "@/types";
import type { ButtonPlace } from "@/lib/buttonsRefused";
import type { BlockPickerSnapshot } from "./blockPickerModel";
import type { CutDatabase } from "./cutDatabasePaste";
import type { CopiedDatabaseSource } from "./serverDatabaseCopies";

export type EditorSelection = ReadonlySet<string>;

export type EditorGraphSync = {
  flush(): Promise<boolean>;
  reread(): Promise<boolean>;
  /** Moves a block the server made here, before the page has it, after the page's earlier changes. */
  place?(blockId: string, spot: EditorBlockSpot): Promise<boolean>;
  /** Runs a change the server makes here, the page's reads waiting for it as for the page's own writes. */
  holding?<T>(task: () => Promise<T>): Promise<T>;
};

/** Where a block goes: after `afterId` among `parentId`'s blocks, or first there. */
export type EditorBlockSpot = { parentId: string | null; afterId: string | null };

export type EditorMoveContext = {
  pages: Page[];
  session: Session;
  onPageChange: (page: Page) => void;
  /** Reads the page list again once the body's page blocks changed pages. */
  onPagesChanged?: () => Promise<unknown>;
  /** Shows the page list with the pages shown ahead of a change in steps as they show now (pagesShownAhead.ts). */
  showPagesAhead?: () => void;
  onStatus?: (message: string, tone?: "default" | "success" | "error") => void;
  /** What a page block's own menu does to its page, as the page's menu does in the sidebar. */
  pageMenu?: EditorPageMenu;
  /**
   * The synced block copy, on another page, an editor of its original's
   * content is shown in, and that page as its editor has it: blocks moved
   * out of the original by keys go beside the copy there (syncedCopyMove).
   */
  syncedCopy?: { blockId: string; page(): NativeEditorGraphAdapter };
};

export type EditorPageMenu = {
  favoritePageIds: readonly string[];
  onFavoriteChange: (pageId: string, favorite: boolean) => Promise<void>;
  onPageMetadataChange: (
    page: Page,
    change: NativePageMetadataChange,
    signal: AbortSignal,
  ) => Promise<boolean | Page | void>;
  /** A page's copy, as its menu makes it; `withoutContent` leaves a database's pages out, `parentId` says where it goes. */
  onDuplicatePage: (page: Page, signal: AbortSignal, options?: PageDuplicationOptions) => Promise<Page>;
};

export type EditorDatabaseAdapters = {
  boardAdapter?: NativeBoardProductAdapter;
  databaseViewAdapter?: NativeDatabaseViewProductAdapter;
  tableAdapter?: NativeTableProductAdapter;
  timelineAdapter?: NativeTimelineProductAdapter;
  formService?: NativeFormService;
  pendingToolbarDataSourceIds: ReadonlySet<string>;
  /** The page is a locked database: its rows stay editable, its views and properties don't. */
  structureLocked?: boolean;
  /** The page is read only because it is being suggested: its databases still take edits (InlineDatabaseBlock). */
  writableWhileSuggesting?: boolean;
  /** Its databases shared with a reader of the page to edit on their own (a container's editableAlone) take edits, the page's lock and trash aside. */
  sharedWritable?: boolean;
  /** The page is read only by its lock alone for someone who may edit it: its databases' own "잠금" still unlocks them (InlineDatabase). */
  lockableUnderPageLock?: boolean;
  /** The reader may comment on the page, read only or not: its databases' cells take comments then. */
  canComment?: boolean;
  /** A database page's own lock, which its view settings lock and unlock. */
  pageLock?: DatabasePageLock;
  /** Opens the database chooser, for the line a menu chose when one did. */
  onChooseDatabase?: (choice?: EditorDatabaseChoice) => void;
  /** What a new inline database's start panel does besides closing. */
  startPanel?: EditorDatabaseStartActions;
  onAddProperty?: (
    source: GraphDataSource,
    type: GraphValueType,
    name: string,
    config?: Record<string, unknown>,
  ) => Promise<GraphProperty | null>;
  onConfiguredView?: (view: GraphView) => void;
};

export type EditorCommit = (
  next: ContentGraph,
  operations: readonly GraphOperation[],
  /**
   * `reshapes`: the change makes, removes or moves blocks, whose text the
   * others have at once: it goes to the server after the next frame, not
   * once typing pauses. `words`, what it wrote in the words of its blocks, which goes back were the server to refuse it.
   */
  change?: { reshapes?: boolean; words?: BlockChangeWords },
) => void;

export type NativeEditorGraphAdapter = {
  readonly pageId: string;
  readonly workspaceId: string;
  readonly session: Session | null;
  readonly generation: number;
  readonly signal: AbortSignal;
  readonly graph: ContentGraph;
  readonly readOnly: boolean;
  /** Its page's buttons run here, whoever may press each (lib/buttonsRefused.ts): the page itself is shown, not a version, preview or slide of it. */
  readonly buttonPlace: ButtonPlace | null;
  /** A full-page database's body is its database, which stays where it is with nothing around it. */
  readonly fixedBody?: boolean;
  readonly collaborationDocument: Y.Doc | null;
  /** Pages and people the @ menu can mention; null where mentions cannot be made. */
  readonly mentionSnapshot: BlockPickerSnapshot | null;
  readonly database: EditorDatabaseAdapters;
  readonly moveContext?: EditorMoveContext;
  readonly pagePlaceholderBlockId: string | null;
  /** Saves waiting changes and reads the page again after the server changed it. */
  readonly graphSync?: EditorGraphSync;
  isCurrent(): boolean;
  observeLocalGraphChanges(listener: LocalGraphListener): () => void;
  /** A change made beside the adapter (a new database) joins the page's history as one made here. */
  localGraphChanged(before: ContentGraph, after: ContentGraph, operations: readonly GraphOperation[]): void;
  text(block: GraphBlock): string;
  changeText(block: GraphBlock, text: string): void;
  updateBlock(block: GraphBlock, content: Record<string, unknown>): void;
  /**
   * Writes what the app read for a block on its own (a bookmark's preview, a
   * video's size) as no step of the page's undo: ⌘Z after making the block
   * takes the block back, not the read. So a button's settings are written,
   * with the blocks inside it that are its own (`parts`: made, or gone with
   * what they hold), which go and come back with the button.
   */
  fillBlock?(block: GraphBlock, content: Record<string, unknown>, parts?: { made?: readonly GraphBlock[]; gone?: readonly string[] }): void;
  /** Hears each fill (`fillBlock`) and each toggle opened or closed (`setToggleCollapsed`). */
  observeFilledBlocks?(listener: BlockFillListener): () => void;
  /** Opens or closes toggles, all in one change and as no step of the page's undo; for reading alone where nothing may be written. */
  setToggleCollapsed(blocks: readonly GraphBlock[], collapsed: boolean): void;
  replaceBlocks(blocks: readonly GraphBlock[]): void;
  /**
   * With openPage, a block turned into a page opens that page once it is
   * made; with database, the page is made a full-page database first, shown
   * as the chosen view. Blocks "전환" doesn't turn stay as they are
   * (blockTurnRule.ts), but for `ownTurn`: a change of kind that keeps what
   * the block holds another way — a bookmark's link in a mention — or that a
   * move makes of its own blocks.
   */
  changeType(
    blockIds: readonly string[],
    type: GraphBlockType,
    options?: { openPage?: boolean; database?: { view?: GraphViewType }; omit?: string; ownTurn?: boolean },
  ): readonly string[];
  insertAfter(afterId: string | null, type?: GraphBlockType, content?: Record<string, unknown>): GraphBlock | null;
  /** A new block last in a container (null: the page's own lines), or right after `after` there (null: first). */
  insertChild(parentId: string | null, type?: GraphBlockType, content?: Record<string, unknown>, after?: string | null): GraphBlock | null;
  insertTabItem(parentId: string, label: string): { item: GraphBlock } | null;
  // A database block may be copied without its rows.
  duplicate(blockIds: readonly string[], options?: { withoutContent?: boolean }): GraphBlock[];
  /**
   * Copies blocks with what they hold and puts the copies where `place` says,
   * as one change. Pages and databases, which are copied on the server, are
   * not copied this way. Returns the copies of the blocks, or none.
   */
  copyBlocks(
    blockIds: readonly string[],
    place: (graph: ContentGraph, copyIds: readonly string[]) => { graph: ContentGraph; operations: GraphOperation[] } | null,
  ): GraphBlock[];
  /**
   * Copies blocks on the server, as pages and databases are copied, and
   * resolves the copies' block IDs, in the blocks' order, once the page has
   * them; none when they can't be copied.
   */
  /** `oneStep`: the copies are the step of the page's history the copying began, one ⌘Z taking them away even before they come. */
  copyOnServer(blockIds: readonly string[], options?: { withoutContent?: boolean; oneStep?: boolean }): Promise<string[]>;
  /**
   * Copies database blocks of one page, this or another, on the server, for a
   * paste, as one copy (serverDatabaseCopies.ts): resolves the copies' block
   * IDs once the page has them, each where `spot` says, asked before they are
   * made for the first (null) and once they are for each (its ID): the server
   * puts it there before the page reads it. `copied` hears the copy's job, by
   * which what is copied beside them names them.
   */
  copyDatabaseBlocks(sources: readonly CopiedDatabaseSource[], spot: (index: number, blockId: string | null) => EditorBlockSpot | null,
    copied?: (jobId: string) => void): Promise<string[]>;
  /**
   * Brings a database block cut from a page back from the trash into this
   * page, as a copy goes; refused, it is on the page it was cut from, or in
   * the trash still. `taken` hears once the server brings it, whatever this
   * tab does; `copied`, where a copy comes instead, that copy's job.
   */
  moveCutDatabaseBlock(source: CutDatabase, spot?: (blockId: string) => EditorBlockSpot | null, heard?: { taken?(): void; copied?(jobId: string): void }): Promise<string>;
  /** Brings a sub-page cut from a page back from the trash under this page, as a copy goes; its block's ID, or null when it isn't in the trash any more. */
  moveCutPageBlock(pageId: string, spot?: (blockId: string) => EditorBlockSpot | null): Promise<string | null>;
  /** Copies a sub-page, of this page or another, under this page for a paste, as a copy goes, naming the copies `besideCopies` made, its name kept inside a block it is pasted with (`carried`); its block's ID, or null when it can't. */
  copyPageBlock(pageId: string, spot?: (blockId: string) => EditorBlockSpot | null, copied?: (jobId: string) => void,
    options?: { besideCopies?: readonly string[]; carried?: boolean }): Promise<string | null>;
  /** Takes blocks off the page; a synced original among `syncedCopiesGo` takes its copies along, as its reader agreed. */
  remove(blockIds: readonly string[], syncedCopiesGo?: ReadonlySet<string>): void;
  move(blockId: string, parentId: string | null, afterId: string | null): void;
  /** Draws a step of the history and sends it; `words`, what it wrote in the words of its blocks. */
  restoreGraph(graph: ContentGraph, operations: readonly GraphOperation[], words?: BlockChangeWords): void;
  /** Turns an inline database into a full-page database in its place, from its block menu. */
  /** With the open page's graph store, the page shows at once in the database's place. */
  turnDatabaseIntoPage(blockId: string, store?: import("@/lib/pageGraphStore").PageGraphStore | null): void;
  /**
   * Turns a full-page database, by its page's block, inline in its place,
   * from its block menu; with the open page's graph store, at once where
   * its page's graph is held in this tab.
   */
  turnDatabaseInline(pageBlockId: string, store?: import("@/lib/pageGraphStore").PageGraphStore | null): void;
  /** Applies a composite layout change, such as a column change, as one graph change. */
  changeLayout(change: (graph: ContentGraph) => { graph: ContentGraph; operations: GraphOperation[] } | null): boolean;
};

/** What a new inline database's start panel can turn it into, in its place. */
export type EditorDatabaseStartActions = {
  previewAuthor?: import("@/lib/databaseStarterCatalog").DatabaseStarterAuthor;
  /**
   * Puts a suggested template's database where the new, still empty one
   * stands or, with a data source, only that new empty source of it.
   */
  applyTemplate(blockId: string, selection: import("@/lib/databaseStarterCatalog").DatabaseStarterSelection, signal: AbortSignal, dataSourceId?: string): Promise<boolean>;
  /**
   * Makes the new, still empty database a linked view of an existing source,
   * which then chooses its view; with a view waiting for its source
   * (`viewId`), that view alone (linkViewInPlaceOperations).
   */
  linkSource(blockId: string, source: DatabaseContainerSource, viewId?: string): Promise<boolean>;
  /**
   * A database just made that linked a source in its place, back from its
   * "새 보기": a new empty database of its own in the block again, shown at
   * once (blankSourceInPlaceOperations), named `name` where its search named it — its source's ID, and whether it
   * was saved.
   */
  blankInPlace?(blockId: string, name?: string): { dataSourceId: string; saved: Promise<boolean> } | null;
  /**
   * A page of the sources to link; `limit` how many, where not the first few or a search's page; `first` those to list first;
   * `leadsHeld`, unsearched, those held in the pages the reader visited next (databaseContainersApi).
   */
  loadDatabaseSources(query: string, cursor: string | undefined, signal: AbortSignal, limit?: number, first?: readonly string[], leadsHeld?: boolean): Promise<DatabaseContainerPickerResponse>;
  /** The same of the sources to build on, People left out, which a database just made links in its place (SOURCES_TO_BUILD_ON). */
  loadSourcesToBuildOn: EditorDatabaseStartActions["loadDatabaseSources"];
  /** The same of those named by every word searched, where that search names a new database (databaseContainersApi `byName`). */
  loadSourcesNamed: EditorDatabaseStartActions["loadDatabaseSources"];
};

/** What an empty page's starter does besides writing. */
export type EditorPageStarterActions = {
  previewAuthor?: import("@/lib/databaseStarterCatalog").DatabaseStarterAuthor;
  /** `name`, the template's as shown, is the database's name at the press (the server names it so). */
  onStartTemplate(selection: import("@/lib/databaseStarterCatalog").DatabaseStarterSelection, signal: AbortSignal, name?: string): Promise<boolean>;
  /**
   * A view to start the page as, or "blank" for "빈 데이터베이스" (fullPageDatabase.ts); `words`, a new database's typed
   * in the start window's field, go after the page's title in its name.
   */
  onStartDatabase(view: GraphViewType | "blank", signal?: AbortSignal, words?: string): Promise<boolean>;
  onStartLinkedDatabase(source: DatabaseContainerSource, signal: AbortSignal): Promise<boolean>;
  loadDatabaseSources(query: string, cursor: string | undefined, signal: AbortSignal): Promise<DatabaseContainerPickerResponse>;
};

export type EditorProps = {
  adapter: NativeEditorGraphAdapter;
  loading: boolean;
  /** Whether the page couldn't be read: a note shows instead of its body, which takes no input. */
  unavailable?: boolean;
  /** An editor inside another editor shows this block's content alone. */
  rootBlockId?: string | null;
  /** An editor inside another editor shows this page's whole body (a synced copy of it), as a nested one: none of the page's own effects. */
  embedded?: boolean;
  /** The body is this one top block alone: an inline database opened as a page. */
  onlyBlockId?: string | null;
  showPageStarter: boolean;
  /** The empty page's one empty line, which the starter's choices replace. */
  pagePlaceholderBlockId?: string | null;
  staticReadOnlySemantics?: boolean;
  onAddParagraph: () => void;
  onAddDatabase: () => void;
  /** Without these the starter offers writing and an inline database. */
  starter?: EditorPageStarterActions;
  /** The starter is this line alone, which starts writing, as a database template's empty body. */
  starterHint?: string;
};

export type BlockItemProps = {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  depth: number;
  selection: EditorSelection;
  setSelection: Dispatch<SetStateAction<EditorSelection>>;
  staticReadOnlySemantics?: boolean;
};
