import { useContext, useLayoutEffect, useMemo, useRef, type MouseEvent, type ReactNode, type RefObject } from "react";
import { blockChildrenDirection } from "@/lib/textDirection";
import { openComments } from "@/components/comments/commentPanelEvents";
import { commentOnOwnBlock } from "./blockOwnComment";
import { useKeptNewCommentMark, useOpenCommentCard } from "@/components/comments/openCommentCard";
import { BlockHandle } from "./BlockHandleGate";
import { ReadOnlyBlockHandle } from "./ReadOnlyBlockHandle";
import { useBlockCommentCount, useBlockCommentUnread, useBlockDiscussionKind, useBlockReactionThreads } from "./blockCommentCounts";
import { requestEditorBlockCommand } from "./editorCommands";
import { pressedPoint } from "@/lib/pressedPoint";
import { blockItemText, blockTypeLabel } from "./blockItemLabels";
import { blockAnchorId } from "./blockHandleModel";
import { ChatBubblesIcon, CommentSmallIcon, SmileIcon, SuggestEditIcon } from "@/icons/leafen";
import { documentPagesAt, followDocumentPress } from "./documentWords";
import { pressesCard } from "./focusedCard";
import { dropTextRangeIn, editorRootOf } from "./editorScope";
import { SyncedMirror } from "./syncedBlockContext";
import { nextBlockSelection } from "./editorSelectionModel";
import { spanBlockSelection } from "./blockSelectionKeyboard";
import { chosenPlace, occurrenceBlockId, placeChoice } from "./blockOccurrences";
import { caretBlockIn, usePageTakesPress } from "./caretShiftPress";
import type { BlockItemProps, EditorSelection } from "./editorRuntimeTypes";
import type { BlockRun } from "./blockRun";
import { caretBesideLine } from "./caretBesideLine";
import { pressBeside } from "./blockFramePress";
import { keysFocusHolder, pressedByFinger } from "@/lib/lastPress";
import { phoneScreen } from "@/lib/screenKind";
import { tapShowsPicture } from "./pictureViewPress";
import { softKeyboardShown } from "@/lib/softKeyboard";
import { BlockCommentAdd, leaveBlockEnd, offersCommentAdd, placeBlockMarks, trackBlockEnd } from "./BlockCommentAdd";
import { usePageBlockHalo } from "@/lib/pageBlockHalo";
import { noteChosenFrame } from "@/lib/chosenBlockFrames";
import { useBlockFlash } from "@/lib/blockFlash";
import { useBlockLongPress } from "./useBlockLongPress";
import { drawnBlockColor, quoteLook } from "./blockMenuShape";
import { placeCaretInCellBox } from "./simpleTableClipboard";
import { useNativeTiptapBlockChosen } from "./nativeTiptapReactContext";
import { readsPageRoom } from "@/components/page/pageRoom";
import { textRangeRunsThrough } from "./textRangeHeld";
import { useHoldsPlaced } from "./boxHoldsPlaced";
import { mayComment } from "./mayComment";
import styles from "./editorStyles.generated.module.css";

// A row the keys' focus is in shows its handles (data-keys-within on them).
keysFocusHolder(styles.blockRow, { on: styles.gutter });

/** A block's own text, where a right click keeps the text menu. */
const BLOCK_TEXT_FIELD = "[data-rt-editable], [data-native-caption], [data-native-table-cell], pre";

/** A line's block's own text — a paragraph's, a heading's, a list item's, code's — not a
 *  caption's or a nested block's. */
function ownText(group: HTMLElement) {
  return [...group.querySelectorAll<HTMLElement>('[data-native-text="true"], [data-native-code="true"]')]
    .find((field) => field.closest(`.${styles.blockGroup}`) === group) ?? null;
}

/**
 * Whether a text highlight left from before (⌘A's first press, a drag) runs
 * through a block as it is chosen: it hides it (EditorCanvas .editable). Told
 * on the block as it is chosen, not read by the rule from its choice: then
 * choosing or letting go of a block restyled every line in it (2026-12-06:
 * about half a second for a toggle of 30,000 lines).
 */
function textRangeThrough(group: HTMLElement | null) {
  return !!group && textRangeRunsThrough(group);
}

/**
 * A block's chosen wash, and the marks its choice puts on its frame
 * (data-selected, data-hides-text): this part alone draws again as the block
 * is chosen or let go, not the block's whole view — at ⌘A every block's view
 * drew again, some 2.6 s of script on a page of 30,000 lines at CPU ×2
 * (2026-12-06). Unchosen it shows what the frame gives it (a margin card's
 * flash, a page menu's halo). The text highlight is read as it draws, before
 * any block's marks are written: read between them, each block's read laid
 * the page out again (the browser lays it out to read a selection).
 * A block drawn already chosen — a duplicate's copy, blocks a paste brings
 * in, a block an Undo brings back — marks its frame as it first draws too:
 * the frame's own ref is set only after its children's layout effects ran,
 * so there the frame is the wash's parent.
 * The wash's box stays in the frame, hidden while the block is not chosen:
 * a box put into the frame or taken out of it as the block is chosen or let
 * go made the browser restyle everything the frame holds (the page's
 * relational rules), some 1.3 s at CPU ×1 for an open toggle of 30,000
 * lines at each choice; a box shown or hidden restyles itself alone.
 */
function ChosenWash({ blockId, frame, children }: { blockId: string; frame: RefObject<HTMLDivElement | null>; children: ReactNode }) {
  const selected = useNativeTiptapBlockChosen(blockId);
  const hidesText = selected && textRangeThrough(frame.current);
  const wash = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const group = frame.current ?? wash.current?.parentElement;
    if (!group) return;
    if (selected) group.setAttribute("data-selected", "true");
    else group.removeAttribute("data-selected");
    if (hidesText) group.setAttribute("data-hides-text", "true");
    else group.removeAttribute("data-hides-text");
    // Kept where a key asks whether the page holds a choice (lib/chosenBlockFrames).
    noteChosenFrame(group, selected);
    return () => noteChosenFrame(group, false);
  }, [frame, selected, hidesText]);
  return (
    <>
      <span ref={wash} className={selected ? styles.selectionHalo : undefined} hidden={!selected} aria-hidden="true" />
      {selected ? null : children}
    </>
  );
}

// The blocks that are one drawn thing, a file, a picture, a card or a button, with no words or lines of their own typed in them.
const DRAWN_KINDS: ReadonlySet<string> = new Set(["file", "image", "video", "audio", "pdf", "embed", "bookmark", "link_preview", "equation", "button", "template"]);

/**
 * Whether `button` is a part of the drawn thing its block is: a file's name, an empty picture's row, a video's play,
 * the tools over a player, a button's own pill, and the bar over a synced block. Its press is its own, its right press
 * the block's, as one beside it. A window the block opened is drawn elsewhere, its settings in the page are a panel of
 * their own, and its comment marks stand beside its body.
 */
function drawsButton(button: Element) {
  if (!button.matches("button") || button.closest("[data-block-panel]")) return false;
  const group = button.closest(`.${styles.blockBody}`)?.closest<HTMLElement>(`.${styles.blockGroup}`);
  return DRAWN_KINDS.has(group?.dataset.blockType ?? "") || button.closest(`.${styles.syncedToolbar}`) !== null;
}

// The blocks whose box may reach past the page's column, to the page itself (pageRoom.ts).
const PAGE_ROOM_KINDS: ReadonlySet<string> = new Set(["image", "video", "pdf", "embed"]);

/** A chosen block's editor holds no caret and no text range (useBlockSelectionKeys). */
function leaveNoCaret(root: Element | null) {
  if (document.activeElement instanceof HTMLElement && document.activeElement.isContentEditable) document.activeElement.blur();
  dropTextRangeIn(root);
}

export function BlockFrame({
  adapter,
  block,
  children,
  depth,
  selection,
  setSelection,
  nested,
  run,
  occurrence = block.id,
}: BlockItemProps & { children: ReactNode; nested?: ReactNode; run?: BlockRun; occurrence?: string }) {
  // A block shown again in a synced copy leaves the page's link to it to
  // the original.
  const mirrored = useContext(SyncedMirror);
  // A full-page database's database is its page: it isn't moved, turned or
  // removed as a block.
  const fixed = adapter.fixedBody === true && !block.parentId;
  // A simple table's mark counts and opens its rows' discussions too (useBlockCommentCount).
  const tableRowIds = useMemo(() => block.type === "table" ? adapter.graph.blocks
    .filter((candidate) => candidate.parentId === block.id && candidate.type === "table_row").map((candidate) => candidate.id) : undefined,
  [adapter.graph.blocks, block.id, block.type]);
  const commentCount = useBlockCommentCount(block.id, tableRowIds);
  const openCard = useOpenCommentCard(block.id);
  // A new comment being written here counts on the mark, with a dot — not a
  // picture's, whose comments are counted on its own tools as they are sent
  // (ImageBlockTools).
  const keptComment = useKeptNewCommentMark(block.id), writesComment = Boolean(openCard?.composing || keptComment);
  const markCount = commentCount + (writesComment && block.type !== "image" ? 1 : 0);
  const reactionThreads = useBlockReactionThreads(block.id);
  const unreadDiscussion = useBlockCommentUnread(block.id, tableRowIds);
  const discussionKind = useBlockDiscussionKind(block.id, tableRowIds);
  const flashTurn = useBlockFlash(block.id);
  const suggestionsOnly = discussionKind === "suggestion";
  // A line with no discussion offers "💬+" at its end to whoever may comment
  // on the page; one with a mark or a card
  // there offers none.
  const offersComment = !mirrored && !fixed && mayComment(adapter) && offersCommentAdd(block) && markCount === 0 && reactionThreads.length === 0;
  // Whether the press began in an inline database: a tab chosen as it is
  // pressed may draw the database anew (a view waiting for its source among
  // linked ones) before the press's mousedown, which then reaches the block.
  const pressedInDatabase = useRef(false);
  // Its row, whose handles are drawn while the pointer is at it (drawnHandles).
  const row = useRef<HTMLDivElement>(null);
  // Its marks stand placed against the row (boxHoldsPlaced).
  useHoldsPlaced(row, !mirrored && (markCount > 0 || reactionThreads.length > 0));
  // The block chosen alone where it is drawn here — in a synced copy that
  // draws it again, there (blockOccurrences) — or as it is when it already is.
  const chooseHere = (current: EditorSelection) => current.has(block.id) && (current.size > 1 || chosenPlace(current, block.id) === occurrence)
    ? current : placeChoice(new Set([block.id]), [[block.id, occurrence]]);
  function select(event: MouseEvent<HTMLDivElement>) {
    if (fixed) return;
    // A right press on a chosen block keeps the chosen blocks for its menu
    // (openMenu), which works on all of them (three chosen, a right click on
    // the divider among them opens "블록 3개").
    if (event.button !== 0 && selection.has(block.id)) return;
    // The card of a block that isn't chosen lets go of those that are: the arrows go on from the one pressed (focusedCardChoice).
    if (pressesCard(event, block.type) && !selection.has(block.id)) {
      setSelection((current) => current.size ? new Set() : current);
    }
    if (event.target instanceof Element && event.target.closest("[data-rt-editable],button,input,a")) return;
    // A press in a block's own panel — a button's settings — is the panel's: its message box takes the caret where
    // pressed and its room chooses nothing (a page's button: a letter typed after goes in the message).
    if (event.target instanceof Element && event.target.closest("[data-block-panel]")) return;
    // A press in an inline database works its cells, views and menus and
    // leaves the block unselected; its handle selects it, and
    // Shift with the caret in the page's text the blocks up to it (below).
    if (pressedInDatabase.current || (event.target instanceof Element && event.target.closest("[data-inline-database-wrapper]"))) return;
    // A click in an editor inside this block is that editor's.
    if (editorRootOf(event.target) !== editorRootOf(event.currentTarget)) return;
    // The innermost block pressed is the one chosen — a picture nested under a
    // line, not the line; the press reaches the
    // blocks around it after, and a column's gap still chooses its columns.
    // Beside its "+ ⋮⋮", and off a framed block's own box — beside an embed's
    // frame — it is the block that one stands in that is pressed, and on the
    // page no block (blockFramePress).
    const beside = event.target instanceof Element ? pressBeside(event.target, event.clientX) : null;
    if (beside && !beside.on) return;
    const inner = beside ? beside.on : event.target instanceof Element ? event.target.closest(`.${styles.blockGroup}`) : null;
    if (inner && inner !== event.currentTarget && !(inner instanceof HTMLElement && inner.dataset.blockType === "column")) return;
    // A press in a simple table cell's room past its text — under a short
    // cell's line in a row another cell makes taller — puts the caret at the
    // end of that cell's text and chooses nothing (pressed under the text's
    // end or at the room's start corner, a letter typed after goes there). It
    // chose the whole table, and the letters typed next went nowhere.
    const cellRoom = !adapter.readOnly && event.button === 0 && !(event.shiftKey || event.metaKey || event.ctrlKey || event.altKey)
      && event.target instanceof Element ? event.target.closest("[data-native-table-cell]") : null;
    if (cellRoom) {
      event.preventDefault();
      placeCaretInCellBox(cellRoom, "end");
      return;
    }
    // A phone's tap on a picture shows it full screen and chooses nothing (pressShowsPicture); the caret the
    // engine's release would put at the picture goes as a chosen block's does.
    if (tapShowsPicture(event.target)) {
      const root = editorRootOf(event.currentTarget);
      leaveNoCaret(root);
      window.addEventListener("mouseup", () => leaveNoCaret(root), { once: true });
      return;
    }
    // A finger's tap anywhere on a line's block — beside its text, on its
    // bullet or number, in the room above or below it — puts the caret in its
    // text, nearest the tap; the block is chosen from its own ways, its
    // handle and its menu (2026-11-09: a tap on the 6px past a line's end on
    // a phone chose the block). The mouse's click there chooses it. On a phone
    // a bullet or number tapped with the keyboard down puts nothing down and
    // raises no keyboard, so a tap meant to read doesn't open the keyboard
    // over the page (with the keyboard up the caret goes to the line's start,
    // as here).
    if (pressedByFinger()) {
      const text = ownText(event.currentTarget);
      if (text) {
        event.preventDefault();
        const markerAtRest = phoneScreen() && !softKeyboardShown() && event.target instanceof Element && event.target.closest("[data-list-marker]");
        if (!adapter.readOnly && !markerAtRest) caretBesideLine(text, { x: event.clientX, y: event.clientY });
        return;
      }
    }
    // A press on a drawn document's pages chooses its words, as it does in any document (documentWords); one that chose
    // none chooses nothing, the block neither, and leaves no caret. The right button's leaves both as they are, for the
    // browser's own menu (openMenu).
    const pages = documentPagesAt(event.target);
    if (pages && event.button !== 0) return;
    if (pages && !(event.shiftKey || event.metaKey || event.ctrlKey)) {
      const root = editorRootOf(event.currentTarget);
      const choosesNothing = () => setSelection((current) => current.size ? new Set() : current);
      followDocumentPress(pages, choosesNothing, () => { choosesNothing(); leaveNoCaret(root); });
      return;
    }
    // Shift with the caret or words in another block chooses the blocks from
    // there to this one, as a Shift+press in this one's text does
    // (nativeTiptapProductKeys); ⌘⇧ chooses that
    // block and this one alone, and with blocks chosen takes this one in or
    // out of them, as in its text (blockChoiceTogglePress).
    const toggle = event.shiftKey && (event.metaKey || event.ctrlKey);
    const caretBlock = event.shiftKey && !selection.size ? caretBlockIn(editorRootOf(event.currentTarget)) : null;
    const span = caretBlock && caretBlock !== occurrence ? toggle ? { selection: new Set([occurrenceBlockId(caretBlock), block.id]),
      places: [[occurrenceBlockId(caretBlock), caretBlock], [block.id, occurrence]] as const }
      : spanBlockSelection(adapter.graph, caretBlock, occurrence, null, adapter.pageId) : null;
    if (span && span.selection.size > 1) setSelection(placeChoice(span.selection, span.places));
    else setSelection((current) => {
      // With blocks chosen, Shift chooses from the last of them to this one, as from a caret.
      const last = event.shiftKey && !toggle ? [...current].at(-1) : undefined;
      const through = last === undefined ? null : spanBlockSelection(adapter.graph, chosenPlace(current, last), occurrence, null, adapter.pageId);
      if (through?.selection.size) return placeChoice(through.selection, through.places);
      const next = nextBlockSelection(current, block.id, event.metaKey || event.ctrlKey);
      return next.size === 1 && next.has(block.id) ? placeChoice(next, [[block.id, occurrence]]) : next;
    });
    // Chosen, it leaves no caret: the engine's press would keep the keys that
    // are the chosen block's (Tab, ⌘/, ⌫), which a press shouldn't,
    // and no text range where an IME's syllable would go (2026-11-05). The
    // caret goes with the press and its release themselves, not after them: a
    // letter typed as the press ended went to the caret the browser had put
    // at the nearest text — the code's end, the line under a picture — while
    // it was taken away only on a timer, which Chrome runs after the input
    // waiting (2026-11-20). In the block's editable room the browser puts none
    // down and the focus leaves whatever had it, as the press's own move to
    // the editor did; on a part drawn uneditable (a picture, a player) the
    // press keeps its own focus, and the engine's release, which chooses a
    // picture or an equation as its node and focuses the page for it, is let
    // go of as it ends.
    const root = editorRootOf(event.currentTarget);
    if (!adapter.readOnly && event.target instanceof HTMLElement && event.target.isContentEditable) {
      event.preventDefault();
      if (document.activeElement instanceof HTMLElement && document.activeElement !== document.body) document.activeElement.blur();
    }
    leaveNoCaret(root);
    window.addEventListener("mouseup", () => leaveNoCaret(root), { once: true });
  }

  // Shift and a press on an item or row of this block's inline database, the
  // page's text holding the caret, chooses the blocks from the caret's through
  // this one, as Shift and a press in this one's text would; the view under
  // it never has the press (caretShiftPress.ts).
  const frame = useRef<HTMLDivElement>(null);
  usePageTakesPress(frame, (from) => {
    if (from === occurrence) return;
    const span = spanBlockSelection(adapter.graph, from, occurrence, null, adapter.pageId);
    if (span.selection.size > 1) setSelection(placeChoice(span.selection, span.places));
    const root = editorRootOf(frame.current);
    leaveNoCaret(root);
    window.addEventListener("mouseup", () => leaveNoCaret(root), { once: true });
  });
  // Straight under the page, it reads the page's width (pageRoom.ts).
  const readsRoom = depth === 0 && PAGE_ROOM_KINDS.has(block.type);
  useLayoutEffect(() => readsRoom && frame.current ? readsPageRoom(frame.current) : undefined, [readsRoom]);
  // A flash's wash stands placed against the frame, as a choice's does (data-selected).
  useHoldsPlaced(frame, Boolean(flashTurn));

  // Right-clicking a block opens its menu at the pointer, for the selected
  // blocks when it is one of them. Buttons and fields keep the browser's own
  // menu but the ones a file, a picture or a player is drawn with
  // (drawsButton: a file's row is one button from its name to its end, an
  // empty picture's its whole block), and a part that opened its own menu (a
  // dashboard widget's, a row's) keeps the press. A link the block draws
  // opens its block menu, on its words and beside them (a page block, a
  // contents row, a breadcrumb's page and a bookmark's card); one in a
  // database keeps the browser's. So does a block's own text, its links in
  // it and beside its words too, chosen or not: there the browser's or the
  // app's text menu (spelling, cut, copy, paste, look up) opens, on the web
  // and in the app alike, on one chosen block or several, which the press
  // lets go of — Editor's pointed. A block drawn again in a synced copy opens
  // its own, not the copy's: what is changed there is changed in its original.
  function openMenu(event: MouseEvent<HTMLDivElement>) {
    if (adapter.readOnly || fixed || event.defaultPrevented) return;
    const control = event.target instanceof Element ? event.target.closest("button,input,select,textarea,[data-inline-database-wrapper] a") : null;
    if (control && !drawsButton(control)) return;
    // Over a drawn document's pages the browser's opens, with Copy for the words chosen there.
    if (documentPagesAt(event.target)) return;
    if (event.target instanceof Element && event.target.closest(BLOCK_TEXT_FIELD)) return;
    if (editorRootOf(event.target) !== editorRootOf(event.currentTarget)) return;
    event.preventDefault();
    event.stopPropagation();
    setSelection(chooseHere);
    requestEditorBlockCommand(block.id, "menu", pressedPoint(event), event.currentTarget);
  }

  // A finger resting on a block with no text of its own — a file's or a
  // PDF's row, a picture's frame, a tablet's page line — opens its menu there, as a right click does.
  const holdsMenu = !adapter.readOnly && !fixed;
  const longPress = useBlockLongPress({
    enabled: holdsMenu,
    inner: (target, group) => target.closest(`.${styles.blockGroup}`) === group && !ownText(group),
    open: (point, group) => {
      setSelection(chooseHere);
      requestEditorBlockCommand(block.id, "menu", point, group);
    },
  });

  return (
    <div ref={frame} className={styles.blockGroup} id={mirrored ? undefined : blockAnchorId(block.id)} data-block-id={block.id} data-page-id={adapter.pageId}
      // A block suggested in names its suggestion, whose rejecting hides it at the press (SettlingSuggestionMarks).
      data-suggested-by={typeof block.content.suggestionId === "string" && block.content.suggestionId ? block.content.suggestionId : undefined}
      // Its choice marks it (data-selected, data-hides-text) from ChosenWash.
      data-depth={depth} data-block-type={block.type} data-run={run} style={quoteLook(block)}
      // Its long press is its own, which its page line's style reads (EditorPageLinks.module.css).
      data-holds-menu={holdsMenu ? "" : undefined}
      role="group" aria-label={blockItemText("block.aria", { type: blockTypeLabel(block.type) })} onMouseDown={select}
      onPointerDownCapture={(event) => { pressedInDatabase.current = event.target instanceof Element && event.target.closest("[data-inline-database-wrapper]") !== null; }}
      onContextMenu={openMenu} {...longPress}>
      <div ref={row} className={styles.blockRow} data-type={block.type} role="group" onPointerMove={trackBlockEnd} onPointerLeave={leaveBlockEnd}>
        {/* A column group has no handle of its own, only the blocks in its columns;
            its menu and move window open from the keys and a right press as any block's do, from one never seen. */}
        {!adapter.readOnly && !fixed ? <BlockHandle adapter={adapter} block={block} selection={selection} row={row} unseen={block.type === "column_list"}
          onSelect={() => setSelection(chooseHere)} onRelease={() => setSelection(current => current.size ? new Set() : current)} /> : null}
        {/* A page the reader can't change (locked) keeps a short handle in the app; a published page has none. */}
        {adapter.readOnly && adapter.session && !fixed && block.type !== "column_list" ? <ReadOnlyBlockHandle adapter={adapter} block={block} row={row} onSelect={() => {
          setSelection(placeChoice(new Set([block.id]), [[block.id, occurrence]]));
        }} /> : null}
        <div className={styles.blockBody} data-block-body=""
          data-block-color={drawnBlockColor(block)}>
          {children}
        </div>
        {offersComment ? <BlockCommentAdd row={row} adapter={adapter} block={block} onComment={() => {
          // The block goes unchosen while its comment is written, as its menu's "댓글".
          setSelection((current) => current.size ? new Set() : current);
          commentOnOwnBlock(adapter, block);
        }} /> : null}
        {/* The block's marks stand just past the text column's right edge
            ("💬 1" and "☺ 1"), the discussions'
            mark drawn and named by their kind (useBlockDiscussionKind); a reaction shows
            the outline face whatever emoji was picked. The one comment it opens has the caret in its reply field
            (markCardReply.ts); else the mark keeps the focus as its card opens (CommentsPanel). It says
            it has the card open, for Escape there or a press on it to close it (overlayLayer, openerPress.ts). */}
        {!mirrored && (markCount > 0 || reactionThreads.length > 0) ? (
          <span ref={placeBlockMarks} className={styles.blockMarks} contentEditable={false}>
            {markCount > 0 ? (
              <button type="button" className={styles.blockCommentPill} data-block-comment-count data-discussion-kind={discussionKind}
                data-open={openCard ? "true" : undefined} aria-haspopup="dialog" aria-expanded={Boolean(openCard)}
                title={blockItemText(suggestionsOnly ? "comments.suggestionCount" : "comments.count", { count: markCount })}
                aria-label={blockItemText(suggestionsOnly ? "comments.unresolvedSuggestionsOnBlock" : "comments.unresolvedOnBlock",
                  { count: markCount, type: blockTypeLabel(block.type) })}
                // A new comment kept there alone is taken up again.
                onClick={() => keptComment && commentCount === 0 ? keptComment.takeUp()
                  : openComments({ pageId: adapter.pageId, blockId: block.id, toReply: discussionKind === "comment", ...(tableRowIds?.length ? { tableRowIds } : {}) })}>
                {suggestionsOnly ? <SuggestEditIcon aria-hidden="true" />
                  : discussionKind === "both" ? <ChatBubblesIcon aria-hidden="true" /> : <CommentSmallIcon lines aria-hidden="true" />}
                {writesComment ? <span className={styles.blockMarkDraft} aria-hidden="true" />
                  : unreadDiscussion ? <span className={styles.blockMarkUnread} aria-hidden="true" data-block-comment-unread /> : null}
                <span className={styles.blockMarkCount}>{markCount}</span>
              </button>
            ) : null}
            {reactionThreads.map((thread) => (
              <button key={thread.id} type="button" className={styles.blockCommentPill}
                data-block-reaction-thread={thread.id} aria-haspopup="dialog" aria-expanded={Boolean(openCard)}
                aria-label={blockItemText("comments.reactionThread", { emoji: thread.emoji, people: thread.count })}
                onClick={() => openComments({ pageId: adapter.pageId, blockId: block.id })}>
                <SmileIcon aria-hidden="true" /><span className={styles.blockMarkCount}>{thread.count}</span>
              </button>
            ))}
          </span>
        ) : null}
      </div>
      {/* A block indents its children from its own start (EditorBlocks.module.css):
          one set to a direction, and one that finds it from its words, by
          them (an Arabic list item's children in from the right in a
          left-to-right app); each
          keeps its own direction (blockChildrenDirection). */}
      {nested ? (
        <div className={styles.children} data-direction={blockChildrenDirection(block)}>{nested}</div>
      ) : null}
      {/* A block a margin card was pressed open for washes as chosen for a moment (lib/blockFlash.ts). */}
      <ChosenWash blockId={block.id} frame={frame}>
        {flashTurn ? <span key={flashTurn} className={`${styles.selectionHalo} ${styles.flashHalo}`} data-block-flash aria-hidden="true" />
          : !mirrored && block.type === "child_page" && typeof block.content.childPageId === "string"
            ? <PageMenuHalo pageId={block.content.childPageId} />
            : !mirrored && block.type === "link_to_page" ? <PageMenuHalo pageId={block.id} /> : null}
      </ChosenWash>
    </div>
  );
}

/** A page block's wash while a menu elsewhere — a sidebar row's — works on its page, and a link's while its sidebar row's works on it (pageBlockHalo). */
function PageMenuHalo({ pageId }: { pageId: string }) {
  return usePageBlockHalo(pageId) ? <span className={styles.selectionHalo} data-page-menu-halo aria-hidden="true" /> : null;
}
