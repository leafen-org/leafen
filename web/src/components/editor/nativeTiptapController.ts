import { afterNextPaint } from "@/lib/afterPress";
import { caretOfFocus } from "@/lib/caretOfFocus";
import { pageTitleJoin, rowTitleCaretAtEnd, rowTitleUndo } from "@/lib/inlineDatabaseRequests";
import { databaseRedoCaret } from "./databaseRedoCaret";
import { focusEditableNextFrame } from "./focus";
import { bodyUnseen } from "./pageBodyFrame";
import { showPastedBlocks } from "./pastedBlocksShown";
import { linesTitleMade } from "./pageUndo";
import { keepFreshDatabasesThroughStep } from "@/lib/freshDatabases";
import { invalidateNativeDomSelection } from "@/lib/tiptapDomSelection";
import { TiptapReadOnlyMark } from "@/lib/tiptapReadOnlyMark";
import { Editor, Extension, type Extensions, type NodeViewRenderer } from "@tiptap/core";
import { historyStepDrawing } from "./historyStepDrawing";
import { ReplaceStep } from "@tiptap/pm/transform";
import type { Mark, Node } from "@tiptap/pm/model";
import { editorBlockById } from "./editorBlockIndex";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { createNativeEditorUndoOwner } from "./nativeEditorUndoOwner";
import {
  createNativeTiptapBinding, nativeProjectionMeta, nativeTiptapSelection,
  projectedBlocks, restoreNativeTiptapSelection, type NativeRelativeSelection,
} from "./nativeTiptapBinding";
import { nativeTiptapBlocks, type NativeProjectionCache } from "./nativeTiptapGraph";
import { nativeTiptapGraphChange, nativeTiptapStructureChanged } from "./nativeTiptapGraphChange";
import { NativeTiptapKeys } from "./nativeTiptapKeys";
import { AppleTouchPlainText } from "./appleTouchPlainText";
import { CompositionEndKey } from "./compositionEndKey";
import { NativeTiptapWidgetSelection } from "./nativeTiptapWidgetSelection";
import { CaretLetsBlocksGo } from "./caretLetsBlocksGo";
import { NativeTiptapDomRead } from "./nativeTiptapDomRead";
import { NativeTiptapCaretScroll } from "./nativeTiptapCaretScroll";
import { keyLineSteps, typedUndoStart, typingOverLines } from "./nativeTiptapUndoStart";
import { NativeTiptapCodeColors } from "./nativeTiptapCodeColors";
import { NativeTiptapCaretLine } from "./nativeTiptapCaretLine";
import { NativeTiptapChosenAtoms } from "./nativeTiptapChosenAtoms";
import { NativeTiptapFieldKeys } from "./nativeTiptapFieldKeys";
import { NativeTiptapSyncedCopyBackspace } from "./syncedCopyBackspace";
import { NativeTiptapStructureKeys } from "./nativeTiptapStructureKeys";
import { NativeTiptapEngineKeymap, NativeTiptapMergeKeys } from "./nativeTiptapMergeKeys";
import { landsBesideBlocks } from "./nativeTiptapDropCursor";
import { NATIVE_PASTE_RULES, NativeTiptapClipboard, pasteAtDocStart } from "./nativeTiptapClipboard";
import { NativeTiptapCopiedWords } from "./nativeTiptapCopiedWords";
import type { PastedBlock } from "./markdownPaste";
import type { TitleSplit } from "./pageBodyStart";
import { newNativeTiptapAttrs } from "./nativeTiptapIdentity";
import { copiedLines } from "./blockClipboard";
import { pasteServerBlocks, type ServerPastePlace } from "./nativeTiptapServerPaste";
import { pastesServerBlocks } from "./serverPastedBlocks";
import { nativeTiptapExtensions } from "./nativeTiptapSchema";
import { reconcileNativeTiptapProjection } from "./nativeTiptapProjection";
import { NativeTiptapCopyIndicator } from "./nativeTiptapCopyIndicator";
import { NativeTiptapCommentPending } from "./nativeTiptapCommentPending";
import { NativeTiptapLinkTarget } from "./nativeTiptapLinkTarget";
import { NativeTiptapEquationDraft } from "./nativeTiptapEquationDraft";
import { NativeTiptapQuoteHolder } from "./nativeTiptapQuoteHolder";
import { NativeTiptapBlockRuns } from "./nativeTiptapBlockRuns";
import { nativeTiptapFieldHolding } from "./nativeTiptapTextFields";
import { NativeTiptapInputRules } from "./nativeTiptapInputRules";
import { nativeTiptapProductKeys } from "./nativeTiptapProductKeys";
import { createNativeTiptapSuggestions } from "./nativeTiptapSuggestions";
import { NodeSelection, Plugin, Selection, TextSelection } from "@tiptap/pm/state";
import { pmOffsetAt } from "./nativeTiptapInline";
import type { SuggestingMode } from "./suggestingMode";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { CARET_SCROLL_MARGIN, CARET_SCROLL_THRESHOLD, keepCaretClear } from "./nativeTiptapCaretClear";
import { caretFromField, pressesFromFields } from "./pressedFromField";
import { letViewRowsGo } from "@/lib/stepRowChoice";
import { showStepped } from "./steppedInSight";
import { keepReadersUndoPress } from "./readerPageHistory";

/**
 * What a person holds when an action begins or ends: a caret, blocks chosen
 * with none, or nothing. Undo and Redo give it back: blocks taken away
 * chosen come back chosen, and the Redo that
 * takes them away again leaves nothing chosen and no caret.
 */
type Held = { text?: NativeRelativeSelection; caret: boolean; chosen: readonly string[]; marks?: readonly Mark[] | null };

/** One engine view belongs to one page generation and collaborative document. */
export function createNativeTiptapController(
  getAdapter: () => NativeEditorGraphAdapter,
  options: { rootId?: string | null; onlyBlockId?: string | null; extensions?: Extensions; nodeViews?: Readonly<Record<string, NodeViewRenderer>>;
    suggesting?(): SuggestingMode; selectBlocks?(blockId: string | null, at?: string): void; onPasteRefused?(error: RangeError): void;
    chosenBlocks?(): ReadonlySet<string>; chooseBlocks?(ids: readonly string[], places?: ReadonlyMap<string, string>): void;
    linkHref?(href: string): string } = {},
) {
  const initial = getAdapter();
  const document = initial.collaborationDocument;
  if (!document && !initial.readOnly) throw new Error("A writable native editor requires its collaborative document.");
  const rootId = options.onlyBlockId ? initial.graph.blocks.find(block => block.id === options.onlyBlockId)?.parentId ?? null : options.rootId ?? null;
  let disposed = false;
  // The blocks as last projected, made again only where they changed (nativeTiptapBlocks).
  const projected: NativeProjectionCache = new Map();
  // A press that came from a field in the page into its text, until its mouseup.
  const fieldPresses = pressesFromFields();
  const isCurrent = () => {
    const adapter = getAdapter();
    return !disposed && adapter.isCurrent() && !adapter.signal.aborted
      && adapter.pageId === initial.pageId && adapter.generation === initial.generation
      && adapter.collaborationDocument === document;
  };
  const canWrite = () => !!document && isCurrent() && !getAdapter().readOnly && owner?.isCurrent() === true;
  const suggestions = createNativeTiptapSuggestions({ adapter: getAdapter, mode: () => options.suggesting?.(), current: isCurrent,
    settled(blockId, caret, moved) {
      if (!isCurrent()) return;
      binding?.flushDeferred();
      project(nativeTiptapBlocks(getAdapter().graph, document, editor.schema, rootId, initial.pageId, options.onlyBlockId, projected));
      const current = projectedBlocks(editor.state.doc).find(block => block.nativeId === blockId && block.node.isTextblock);
      if (!moved && editor.isFocused && current && caret !== null) editor.view.dispatch(editor.state.tr
        .setSelection(TextSelection.create(editor.state.doc, current.contentFrom + pmOffsetAt(current.node.content, caret)))
        .setMeta(nativeProjectionMeta, true).setMeta("addToHistory", false));
    },
  });
  const canInput = () => canWrite() || !!document && suggestions.active() && getAdapter().graph.blocks.length > 0; // no caret where nothing can be suggested on (an empty page)
  const held = (state = editor.state): Held => {
    const chosen = options.chosenBlocks?.();
    // The chosen blocks the page still holds, each looked up by its ID: gathered from all of the page's blocks, every
    // key over one line chosen in 30,000 went through them twice (before its step and after it).
    const graph = chosen?.size ? getAdapter().graph : null;
    return { caret: editor.view.hasFocus(), chosen: graph ? [...chosen!].filter(id => editorBlockById(graph, id)) : [],
      text: document ? binding?.selection(state) ?? nativeTiptapSelection(state, document) : undefined, marks: state.storedMarks };
  };
  // Taking the chosen blocks away leaves nothing in hand.
  const heldAfter = (before: Held, state?: typeof editor.state): Held => {
    const after = held(state);
    return before.chosen.length && !after.chosen.length && !after.caret ? { caret: false, chosen: [] } : after;
  };
  let owner: ReturnType<typeof createNativeEditorUndoOwner<Held>> | null = null;
  function acquireHistory() {
    if (!document || owner || getAdapter().readOnly) return;
    owner = createNativeEditorUndoOwner<Held>(getAdapter, (saved, changed) => {
      sync();
      if (changed && isCurrent()) showStepped(editor.view.dom, changed, saved?.caret === true);
      if (!saved || !isCurrent() || databaseRedo.placed()) return;
      if (saved.text) editor.view.dispatch(restoreNativeTiptapSelection(editor.state.tr, document, saved.text, saved.marks)
        .setMeta(nativeProjectionMeta, true).setMeta("addToHistory", false));
      options.chooseBlocks?.(saved.chosen);
      if (saved.chosen.length || !saved.text) letGoOfText();
      else if (!caretInDatabaseBack() && saved.caret) { editor.view.focus(); letViewRowsGo(); }
    }, () => held(), (forward) => { historyStep(forward); });
  }
  const databaseRedo = databaseRedoCaret(() => getAdapter().graph, initial.pageId, ids => options.chooseBlocks?.(ids)), drawing = historyStepDrawing(() => binding);
  /**
   * A database a history step leaves chosen leaves the caret in the page, at
   * the start of the line before it, not in its title nor the whole of it
   * chosen with the focus nowhere; with no line before or after it, at the
   * start of the page's title.
   */
  function caretInDatabaseBack() {
    const { selection, doc } = editor.state;
    if (!(selection instanceof NodeSelection) || !String(selection.$from.parent.attrs.kind).includes("database")) return false;
    const before = Selection.findFrom(doc.resolve(selection.from), -1, true);
    const near = before ?? Selection.findFrom(doc.resolve(selection.to), 1, true);
    if (!near) {
      const title = pageTitleJoin(initial.pageId);
      if (!title?.caretAtStart) return false;
      title.caretAtStart();
      return true;
    }
    const at = before ? before.$from.start() : near.from;
    editor.view.dispatch(editor.state.tr.setSelection(TextSelection.create(doc, at)).setMeta("addToHistory", false));
    editor.view.focus();
    return true;
  }
  /** A paste with blocks the server makes: copied or cut databases and pages (nativeTiptapServerPaste.ts). */
  const pasteDatabases = (blocks: readonly PastedBlock[], place: ServerPastePlace) => pasteServerBlocks<Held>({ adapter: getAdapter, owner: () => owner, canWrite, held,
    choosing: (chosen) => ({ caret: false, chosen }), sync, choosePasted, chosenBlocks: () => options.chosenBlocks?.() }, blocks, place);
  /**
   * Chosen blocks leave no caret and no chosen words showing. The text
   * loses the focus at once; its range, which
   * shows nothing out of focus, goes once the frame is painted: taken away
   * at the press, it laid out the page the paste had just changed (2026-11-15:
   * a 1,031-block page at CPU ×2). A syllable started meanwhile over the
   * chosen blocks drops it itself (useBlockSelectionKeys). What stands in the
   * text and took the focus meanwhile keeps its own caret: a table's cell
   * chosen again by the step that took back what was typed on it.
   */
  function letGoOfText() {
    editor.view.dom.blur();
    afterNextPaint(() => {
      if (editor.isDestroyed || editor.view.hasFocus()) return;
      const shown = window.getSelection(), at = shown?.anchorNode, text = editor.view.dom;
      if (at && text.contains(at) && !caretOfFocus(at, text)) shown!.removeAllRanges();
    });
  }
  /** Pasted blocks are chosen with no caret, copied blocks shown (pastedBlocksShown), and a Redo chooses them again. */
  function choosePasted(ids: readonly string[], copied = false) {
    if (copied) showPastedBlocks(editor.view.dom, ids, editor.view.hasFocus()); options.chooseBlocks?.(ids);
    letGoOfText();
    owner?.noteAfter({ caret: false, chosen: ids });
  }
  // A read-only view of the same document observes text without replacing
  // the writable view's history owner. Permission regrant acquires it in sync.
  acquireHistory();
  type Step = NonNullable<ReturnType<ReturnType<typeof createNativeEditorUndoOwner<Held>>["run"]>>;
  const typedOver = typingOverLines<Step>(), keySteps = keyLineSteps<Step>(); // a run of keys' line changes is one step (keyLineSteps)
  const binding = document ? createNativeTiptapBinding({
    document, canWrite: canInput, deferProjection: () => drawing.holds() || suggestions.deferProjection(),
    changeStructure(before, after) {
      getAdapter().changeLayout(graph => nativeTiptapGraphChange(graph, before, after, rootId));
    },
    captureLocal(before, after, change, transaction, structureChanged) {
      if (suggestions.active()) return;
      const structural = (structureChanged ?? nativeTiptapStructureChanged(projectedBlocks(before.doc), projectedBlocks(after.doc)))
        || !!transaction.getMeta("uiEvent") || !!transaction.getMeta("nativeInputRule") || transaction.steps.some(step => !(step instanceof ReplaceStep));
      const activeField = (state: typeof before) => nativeTiptapFieldHolding(state.doc, state.selection.from, state.selection.to, () => projectedBlocks(state.doc));
      const typing = transaction.steps.length > 0 && transaction.steps.every(step => {
        if (!(step instanceof ReplaceStep)) return false;
        let textOnly = true;
        step.slice.content.descendants(node => { if (!node.isText) textOnly = false; });
        return textOnly;
      });
      const startState = typedUndoStart(before, transaction, typing);
      const first = activeField(startState), last = activeField(after);
      const capture = typing && !transaction.getMeta("uiEvent") && first && last
        && first.block.id === last.block.id && first.field === last.field ? {
          key: `${first.block.nativeId}/${first.field}`,
          from: startState.selection.from - first.contentFrom, to: after.selection.to - last.contentFrom, time: transaction.time,
        } : undefined;
      const start = held(startState), keyed = keySteps.joins(transaction, structural && !typing, after), joined = typedOver.joins(transaction, typing) ?? keyed;
      let ran = false; const once = () => { ran = true; change(); };
      if (joined) owner?.follow(joined, once, () => heldAfter(start, after));
      if (ran) return;
      const made = owner?.run(once, structural, start, () => heldAfter(start, after), capture, typedOver.composition(transaction));
      typedOver.made(made, before, transaction); keySteps.made(made, before, transaction);
    },
    undo: historyStep,
  }) : null;
  /** ⌘Z or ⌘⇧Z in the page: whether it took a step (or one waits its turn). */
  function historyStep(forward: boolean, apply?: boolean) {
    if (suggestions.active() || !isCurrent()) return false;
    const titleLines = apply === false ? [] : linesTitleMade(initial.pageId, getAdapter().graph);
    if (apply !== false) keepFreshDatabasesThroughStep();
    databaseRedo.stepping(forward && apply !== false);
    if (drawing.step(apply !== false, () => owner?.undo(forward, apply))) {
      // The line a title's Enter made going, the caret goes back to the title; coming back, to it; in a body kept unseen, it stays in the title (pageBodyFrame).
      const stands = (id: string) => getAdapter().graph.blocks.some(block => block.id === id);
      if (!forward && titleLines.some(id => !stands(id))) {
        const title = pageTitleJoin(initial.pageId);
        if (title?.caretAtEnd) title.caretAtEnd(); else if (!bodyUnseen(editor.view.dom)) rowTitleCaretAtEnd(initial.pageId);
      }
      const back = forward && apply !== false ? linesTitleMade(initial.pageId, getAdapter().graph).find(id => !titleLines.includes(id)) : undefined;
      if (back && !bodyUnseen(editor.view.dom)) focusEditableNextFrame(back, "start");
      return true;
    }
    // With the body's Undos used up, the next undoes what was typed in the
    // page's title, its caret going there.
    return !forward && apply !== false && (!!pageTitleJoin(initial.pageId)?.undoTyped?.() || rowTitleUndo(initial.pageId));
  }
  const access = Extension.create({
    name: "nativeEditorAccess",
    addProseMirrorPlugins: () => [new Plugin({
      filterTransaction: tr => !tr.docChanged || tr.getMeta(nativeProjectionMeta) || canInput(),
      props: { handleDOMEvents: {
        // Native block/file drops are owned by the enclosing product drop
        // layer, and a sidebar page is not text. Consume PM's default
        // UUID/plain-text insertion while leaving the event available to
        // that native graph/history owner.
        drop: (_view, event) => !!event.dataTransfer && landsBesideBlocks(event.dataTransfer),
        // A native drag source (a block handle, a tab) belongs to its drop
        // targets; the engine must not start a text drag of its own from it.
        dragstart: (_view, event) => event.target instanceof Element && !!event.target.closest("[data-native-drag-source]"),
        // PM skips editing keymaps when editable=false. Consume browser Undo
        // here so a readonly selection cannot undo another editable DOM; what
        // the reader did on the page is still taken back (Editor.tsx).
        keydown: (_view, event) => {
          if (canInput() || !primaryModifier(event) || !["z", "y"].includes(chordLetter(event))) return false;
          keepReadersUndoPress(event);
          return true;
        },
      } },
    })],
  });
  const editor = new Editor({
    // Tiptap's core keys come from NativeTiptapEngineKeymap, with the Mac's meanings, first as Tiptap's own come; copied
    // words' text for other apps from NativeTiptapCopiedWords. No notice of deleted content, which nothing here reads: it
    // mapped every range a change touched through each later step, 17 of the 32 s 10,000 lines took to become headings.
    enableCoreExtensions: { keymap: false, clipboardTextSerializer: false, delete: false },
    extensions: [NativeTiptapEngineKeymap, TiptapReadOnlyMark, ...nativeTiptapExtensions(options.nodeViews, options.linkHref),
      NativeTiptapKeys, NativeTiptapWidgetSelection, AppleTouchPlainText, CompositionEndKey, NativeTiptapDomRead,
      CaretLetsBlocksGo.configure({ chosen: options.chosenBlocks, letGo: () => options.chooseBlocks?.([]) }),
      NativeTiptapCaretScroll, NativeTiptapCodeColors, NativeTiptapCaretLine, NativeTiptapChosenAtoms, NativeTiptapCopyIndicator,
      NativeTiptapCommentPending, NativeTiptapLinkTarget, NativeTiptapEquationDraft, NativeTiptapQuoteHolder,
      NativeTiptapBlockRuns, NativeTiptapFieldKeys, NativeTiptapSyncedCopyBackspace.configure({ adapter: getAdapter, rootId }),
      NativeTiptapStructureKeys,
      NativeTiptapMergeKeys.configure({ pageId: () => initial.pageId, undo: () => { owner?.undo(false); },
        removeWith: (blockId, change) => heldRun(() => { change(); getAdapter().remove([blockId]); }), withNextUndo: step => owner?.withNext(step) }),
      NativeTiptapInputRules.configure({ enabled: () => !suggestions.active() }), NativeTiptapClipboard.configure({
        ...(options.onPasteRefused ? { onRefused: options.onPasteRefused } : {}), onBlocksPasted: choosePasted, onDatabasesPasted: pasteDatabases, page: getAdapter }),
      NativeTiptapCopiedWords.configure({ linesCopy: (lines, cut) => copiedLines(getAdapter(), lines, cut) }), access, suggestions.extension,
      nativeTiptapProductKeys({ adapter: getAdapter, selectBlocks: options.selectBlocks, chooseBlocks: options.chooseBlocks, chosenBlocks: options.chosenBlocks,
        choosePasted, run: heldRun, follow: (change, step) => canWrite() ? owner?.followOrRun(change, step) ?? null : null,
        rootId }),
      ...(binding ? [binding.extension] : []), ...(options.extensions ?? [])],
    content: "", editable: canInput(), injectCSS: false, enableInputRules: ["nativeTypedRules"], enablePasteRules: NATIVE_PASTE_RULES,
    editorProps: {
      attributes: { role: "textbox", "aria-multiline": "true", "data-native-editor-content": "true", tabindex: "0" },
      // The caret keeps clear of the page's top and bottom edges: within about
      // 35px of one it scrolls to about 74px from it, its line then 64px
      // clear (clicked, arrowed to or typed in), so a menu opened there ("/",
      // "@") has room.
      scrollThreshold: { top: CARET_SCROLL_THRESHOLD, bottom: CARET_SCROLL_THRESHOLD, left: 0, right: 0 },
      scrollMargin: { top: CARET_SCROLL_MARGIN, bottom: CARET_SCROLL_MARGIN, left: 5, right: 5 },
      handleDOMEvents: {
        // Composing over chosen lines is one Undo with the lines it takes out (typingOverLines).
        compositionstart: (view) => { typedOver.start(view); return false; },
        // A letter typed over chosen code, or over more than one line, goes
        // in through the engine (nativeTiptapDomRead's typesOverLines).
        // A press from a field in the page into its text, kept for its mouseup (pressedFromField).
        pointerdown: fieldPresses.pointerdown,
        pointerup: fieldPresses.pointerup,
        mousedown: fieldPresses.mousedown,
        // A click places the caret without scrolling it into view; it then
        // keeps its distance too, measured where the browser put it (the
        // engine reads that a moment later).
        mouseup: (view, event) => {
          const press = fieldPresses.released();
          // A click in a part the text doesn't run through (a database's
          // table, a widget) places no caret: the page stays where it is
          // rather than rolling back to the caret left in the text (before,
          // a files cell's menu far down a page sent it to the top).
          const island = event.target instanceof Element ? event.target.closest('[contenteditable="false"]') : null;
          if (island && island !== view.dom && view.dom.contains(island)) return false;
          // A press from a field puts the caret where it landed (pressedFromField).
          const placeFromField = press ? caretFromField(view, press) : null;
          window.requestAnimationFrame(() => {
            placeFromField?.();
            if (!view.isDestroyed && view.hasFocus()) keepCaretClear(view.dom);
          });
          return false;
        },
        // Aria announces virtual option focus with synthetic blur/focus while
        // the real caret remains here. Only real DOM focus loss ends this
        // editor's native lease; normal engine focus/input handling stays intact.
        blur: (view, event) => !event.isTrusted && view.dom.ownerDocument.activeElement === view.dom,
      },
    },
  });
  const invalidateSelection = () => invalidateNativeDomSelection(editor.view.root);
  editor.on("beforeTransaction", invalidateSelection); editor.on("focus", invalidateSelection); editor.on("blur", invalidateSelection);
  let previousGraph = initial.graph;
  let previousSuggesting = suggestions.active();
  project(nativeTiptapBlocks(previousGraph, document, editor.schema, rootId, initial.pageId, options.onlyBlockId, projected));

  function heldRun(change: () => void, givesBack?: (held: Held) => Held) {
    const start = held();
    owner?.run(change, true, givesBack?.(start) ?? start, () => { sync(); return heldAfter(start); });
  }

  function project(blocks: readonly Node[]) {
    if (binding) { binding.projectStructure(blocks); return; }
    const tr = reconcileNativeTiptapProjection(editor.state.tr, blocks)
      .setMeta(nativeProjectionMeta, true).setMeta("addToHistory", false);
    if (tr.docChanged) editor.view.dispatch(tr);
  }

  function sync() {
    if (!isCurrent()) return;
    const adapter = getAdapter();
    const modeChanged = previousSuggesting !== suggestions.active();
    previousSuggesting = suggestions.active();
    acquireHistory();
    owner?.observeAdapter();
    suggestions.syncMode();
    if (!canInput()) binding?.cancelComposition();
    if (editor.isEditable !== canInput()) editor.setEditable(canInput());
    const landed = drawing.land(); // a history step's texts are drawn after its blocks (historyStepDrawing)
    if (!suggestions.active() && !landed) binding?.flushDeferred();
    if (previousGraph !== adapter.graph || modeChanged) project(nativeTiptapBlocks(previousGraph = adapter.graph, document, editor.schema, rootId, initial.pageId, options.onlyBlockId, projected));
    if (!suggestions.active() && landed) binding?.flushDeferred();
  }

  return {
    editor,
    sync,
    suggestFormat: suggestions.format,
    suggestMention: suggestions.mention, suggestSlash: suggestions.slash, suggestRemoval: suggestions.remove, stepSuggestions: suggestions.step, suggestLineBelow: suggestions.lineBelow,
    /** Menus/layout commands enter the same causal native history as typing; `givesBack`, what their Undo gives back (phoneSheetUndoCaret.ts). */
    run(change: () => void, givesBack?: (held: Held) => Held) {
      if (canWrite()) heldRun(change, givesBack);
    },
    choosePasted, follow: (change: () => void, step: unknown) => canWrite() ? owner?.followOrRun(change, step) ?? null : null,
    pasteDatabases,
    /** Blocks the server made here are one step of the page's history, and are chosen. */
    adoptServerBlocks(ids: readonly string[]) {
      // A ⌘Z may have taken them away as they came (copyOnServer's oneStep).
      if (!canWrite() || !ids.some((id) => editorBlockById(getAdapter().graph, id) !== undefined)) return;
      sync();
      owner?.run(() => owner?.adoptServerBlocks(ids, { caret: false, chosen: ids }), true, held(), () => ({ caret: false, chosen: ids }));
      options.chooseBlocks?.(ids);
      letGoOfText();
    },
    /** A paste the page's title hands over: the blocks it put in, null when the body can't take it yet. Its Undo and Redo go on in the title (`titleStep`) once the body's own choice is restored. */
    pasteAtStart(blocks: readonly PastedBlock[], titleStep: (forward: boolean) => void) {
      if (!canWrite()) return null;
      sync();
      if (pastesServerBlocks(blocks)) return pasteDatabases(blocks, { afterId: null, titleStep });
      try {
        const { tr, blockIds } = pasteAtDocStart(editor.state, blocks); owner?.withNext((forward) => queueMicrotask(() => titleStep(forward)));
        editor.view.dispatch(tr); owner?.noteAfter({ caret: false, chosen: blockIds });
        return blockIds;
      } catch (error) {
        if (!(error instanceof RangeError)) throw error;
        options.onPasteRefused?.(error);
        return [];
      }
    },
    /** A title's Enter in its text: the words after the caret start a new first line, the caret at its start, one Undo with the title's change (pageBodyStart). */
    startFromTitle(text: string, title: TitleSplit) {
      if (!canWrite()) return false;
      sync();
      const { schema } = editor.state, attrs = newNativeTiptapAttrs("paragraph");
      const tr = editor.state.tr.insert(0, schema.nodes.nativeBlock.create(attrs,
        schema.nodes.nativeText.create(null, text ? schema.text(text) : null)));
      // Undone, the caret goes back where the title was split; done again, to
      // the line's start (after Enter inside the title, ⌘Z and ⌘⇧Z, a typed
      // "z" goes before the new line's first letter).
      owner?.withNext((forward) => {
        const shown = pageTitleJoin(initial.pageId);
        if (shown?.title === (forward ? title.before : title.after)) shown.set(forward ? title.after : title.before, forward ? undefined : title.after.length);
        if (forward) focusEditableNextFrame(attrs.id, "start");
      });
      editor.view.dispatch(tr.setSelection(TextSelection.create(tr.doc, 2)).scrollIntoView());
      editor.view.focus();
      return true;
    },
    dispose() { disposed = true; suggestions.dispose(); owner?.dispose(); editor.destroy(); },
  };
}
