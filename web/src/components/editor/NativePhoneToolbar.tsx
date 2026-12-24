import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { Editor } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PHONE_TOOLS_FOOT_GAP, placePhoneTools } from "@/lib/phoneTools";
import { usePhoneStripUp } from "@/lib/phoneStripUp";
import { bringLineOver, LINE_GAP } from "@/lib/phoneLineInSight";
import { softKeyboardShown } from "@/lib/softKeyboard";
import { ArrowLeftToLine, ArrowRightToLine, AtIcon, ChevronDown, CommentIcon, ImageIcon, KeyboardIcon, MoveDownIcon,
  MoveUpIcon, ToolPlusIcon, Trash, UndoIcon, XCircleOutlineIcon } from "@/icons/leafen";
import { NativeTiptapReactContext, useNativeTiptapAdapter } from "./nativeTiptapReactContext";
import { nativeTiptapSelectionContext } from "./nativeTiptapSelectionContext";
import { givesItsPlace } from "./leafBlockLines";
import { nativeTiptapNestingTransaction } from "./nativeTiptapStructureKeys";
import { projectedBlocks } from "./nativeTiptapBinding";
import { requestEditorBlockCommand } from "./editorCommands";
import { requestNativePhoneMenu } from "./nativePhoneMenuEvents";
import { useSuggestingMode } from "./suggestingMode";
import { phoneTitleCaretKept, phoneTitleToolsBeside, type PhoneTitleTools } from "./phoneTitleTools";
import { commentOnOwnBlock } from "./blockOwnComment";
import { chosenWords, usePhoneChosenWords, type PhoneTool } from "./PhoneSelectionTools";
import { wordsChosenByPerson } from "./inputMethodChoice";
import { phoneStripTools } from "./phoneStripTools";
import { closeStripPanel, currentStripPanel, useStripPanel, watchStripPanel, withStripPanels } from "./stripPanelState";
import { usePhoneMedia } from "./PhoneMediaSheet";
import { StripToolsRow } from "./StripToolsRow";
import { caretAtLineStart, pageLines, sheetChangeTakenBack } from "./phoneSheetUndoCaret";
import styles from "./NativePhoneToolbar.module.css";

// The tools' height (NativePhoneToolbar.module.css); a touch screen wider
// than a phone's has them stand LINE_GAP under the caret's line, a phone's
// strip (its 1px line on top within) at the foot of what shows.
const TOOLS_HEIGHT = 42, STRIP_HEIGHT = 44;

/**
 * Phone caret tools route through the same native editor and block owners.
 * A page's own tools (`title`) show for its title's caret too. On a phone
 * an empty page of its own (`starter`, its starter shown) keeps its title's
 * caret for the template bar there, a database's page and a template's
 * empty ones showing them; a touch screen wider than a phone's shows them
 * under its title on every page, an empty new one's too, its starter left
 * at the page's foot.
 * A phone's are a strip docked on the keyboard, the screen's width, wherever
 * the line is (phoneStripTools.tsx); its "+", "전환" and "A" open
 * their lists in the keyboard's place, the strip on them (stripPanelState.ts),
 * and its picture the media sheet (PhoneMediaSheet). A touch screen wider than a
 * phone's (a tablet, an opened fold) has them as wide as its tools, from 12
 * in, 10 under the caret's line, a soft keyboard up or none, the
 * lists its tools open there in the middle as sheets (PhoneMenu.module.css).
 */
export function NativePhoneToolbar({ title: ownTitle = false, starter = false }: { title?: boolean; starter?: boolean }) {
  const { phone, touch } = useSidebarLayout(true);
  const withTitle = ownTitle && !(phone && starter);
  const live = useContext(NativeTiptapReactContext)!;
  const adapter = useNativeTiptapAdapter(live.adapter);
  const controller = live.controller, editor = controller.editor;
  const { t } = useTranslation("editor");
  const suggesting = useSuggestingMode();
  const toolbar = useRef<HTMLDivElement>(null);
  const [top, setTop] = useState<number | null>(null);
  const [inTitle, setInTitle] = useState(false);
  // The line whose "Aa" turned a phone's strip to its marks, until typing or the caret's going elsewhere.
  const [styling, setStyling] = useState<string | null>(null);
  const [, refresh] = useState(0);
  // The tools are set only when they come, go or move, and drawn again for a
  // change while they show: a desktop or hidden toolbar sets nothing as the
  // page is typed in. The adapter is read as it is, not watched: each change
  // to the page's blocks is a new adapter, and the watch below outlives it, so
  // a line Enter made is still brought up (2026-11-08: a new list line stayed
  // under the tools on Android).
  const topRef = useRef(top), titleShown = useRef(inTitle), latest = useRef(adapter), titled = useRef(withTitle), docked = useRef(phone);
  // A line its "↑" or "↓" moved (a wider touch screen's) and an Undo of a
  // phone sheet's change put the tools away, the keyboard and caret staying,
  // until the next letter typed or press in the page.
  const lowered = useRef(false);
  latest.current = adapter;
  titled.current = withTitle;
  docked.current = phone;
  const place = useCallback((next: number | null, title = false) => {
    if (topRef.current === next && titleShown.current === title) return false;
    topRef.current = next; titleShown.current = title;
    setTop(next); setInTitle(title);
    if (next === null) setStyling(null);
    return true;
  }, []);
  const readOnly = adapter.readOnly;
  useEffect(() => {
    if (!touch || readOnly || suggesting.active) { place(null); return; }
    // The keyboard opening is followed by one reveal once the window settles.
    // A line changed while a sheet held focus ("/", "전환") is revealed
    // once the line has it again (2026-11-01: a heading chosen from "/" stayed
    // under the tools until typed in).
    let typing = false, opening = false, settled = 0, owed = false, drawn: unknown = editor.state;
    // The title's field beside the body is heard while it is found, for its
    // caret and words.
    // A database name's caret kept with the keyboard away keeps its tools,
    // and its going takes them (richCellCaretKept.ts marks the field).
    let heard: Editor | null = null, kept: MutationObserver | null = null;
    const hear = (next: Editor | null) => {
      if (heard === next) return;
      heard?.off("transaction", changed);
      kept?.disconnect();
      next?.on("transaction", changed);
      kept = next ? new MutationObserver(() => schedule()) : null;
      if (next) kept?.observe(next.view.dom, { attributes: true, attributeFilter: ["data-caret-kept"] });
      heard = next;
    };
    // The field the caret is in: the body, or the page's title beside it; a
    // tool a key's focus is on keeps the field it was shown for.
    function caretField(): { field: Editor; title: PhoneTitleTools | null } | null {
      const inTools = Boolean(toolbar.current?.contains(document.activeElement));
      if (editor.isFocused || inTools && !titleShown.current) return { field: editor, title: null };
      const title = titled.current ? phoneTitleToolsBeside(editor.view.dom) : null;
      hear(title?.editor ?? null);
      return title && (title.editor.isFocused || inTools && titleShown.current || phoneTitleCaretKept(title)) ? { field: title.editor, title } : null;
    }
    function update(reveal = false) {
      if (lowered.current) { place(null); return; }
      const at = editor.isDestroyed || !latest.current.isCurrent() ? null : caretField();
      if (!at || !(at.field.state.selection instanceof TextSelection)) {
        owed ||= reveal;
        place(null); return;
      }
      reveal ||= owed;
      owed = false;
      const { field, title } = at;
      const target = title ? null : nativeTiptapSelectionContext(editor.state);
      // The caret gone to another line takes that line's tools, not the marks "Aa" showed.
      setStyling(was => was && was !== target?.block.nativeId ? null : was);
      // Chosen words in the page take their own tools in the same place
      // (PhoneSelectionTools), a caption's and words across lines too; what
      // an input method holds chosen is the caret's (wordsChosenByPerson).
      const choosing = !field.state.selection.empty && wordsChosenByPerson(field.view);
      if (!choosing ? !title && (!target || target.field !== "text") : title && !title.words || !chosenWords(field)) { place(null); return; }
      const viewport = window.visualViewport;
      const height = viewport?.height ?? window.innerHeight;
      // Places are taken from the visual viewport's top, and the tools'
      // fixed place is that plus how far it is panned in the window: iPhone
      // Safari pans it as it scrolls to a field, before the window is put
      // back (phoneWindowHold.ts), and a pinch does; Android Chrome's window
      // shrinks with the keyboard instead (iosViewport.ts resizes-content).
      const shift = document.documentElement.getBoundingClientRect().top + (viewport?.pageTop ?? window.scrollY);
      const caret = field.view.coordsAtPos(field.state.selection.head).bottom - shift;
      const keyboard = softKeyboardShown();
      if (keyboard && !typing) opening = true;
      typing = keyboard;
      // A phone's strip stands at the foot of what shows, on the keyboard,
      // the line high or low. A wider touch screen's tools stand 10 under the
      // caret's line, over the rows of its block under it, with a soft
      // keyboard up or none; where that is past the foot of what shows they
      // stand at that foot.
      // A list a strip's tool opened stands in the keyboard's place, the
      // strip on it, once the keyboard has gone (stripPanelState.ts).
      const opened = docked.current && !keyboard ? currentStripPanel() : null;
      const spot = docked.current ? height - STRIP_HEIGHT - (opened?.height ?? 0)
        : Math.max(44, Math.min(caret + LINE_GAP, height - TOOLS_HEIGHT - PHONE_TOOLS_FOOT_GAP));
      // Unmoved, the tools draw again only for a change of the page.
      if (!place((viewport?.offsetTop ?? 0) + spot, Boolean(title)) && drawn !== field.state) refresh(value => value + 1);
      drawn = field.state;
      // At that foot, the tools cover the page's foot: the caret's line is
      // brought up to stand 10 over them after Enter, typing, pasting, a
      // delete or a caret move, and once the keyboard has opened (the browser
      // brings the line up first: iPhone Safari to the foot of what shows,
      // Android Chrome to the middle of the page).
      if (reveal) bringLineOver(field.view.dom, caret, spot);
    }
    // The editor's blur transaction precedes the button receiving focus.
    // Measure after that focus transfer, so a keyboard-activated tool stays
    // mounted until its native click runs.
    let frame = 0, revealing = false;
    // A change or a caret move asks for the reveal until the frame runs: a
    // paste comes into the page as its new state, then its caret.
    const schedule = (reveal = false) => {
      revealing ||= reveal;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => { const shown = revealing; revealing = false; update(shown); });
    };
    // Typing ends a strip's "Aa" marks (a letter typed after its B goes in
    // bold and the line's tools come back).
    const changed = ({ transaction }: { transaction: { docChanged: boolean; selectionSet: boolean } }) => {
      if (transaction.docChanged) setStyling(null);
      schedule(transaction.docChanged || transaction.selectionSet);
    };
    const settle = () => schedule();
    const moved = () => {
      update();
      if (!opening) return;
      window.clearTimeout(settled);
      settled = window.setTimeout(() => { opening = false; update(true); }, 250);
    };
    const raise = (event: Event) => {
      if (!lowered.current || event.type === "pointerdown" && toolbar.current?.contains(event.target as Node)) return;
      lowered.current = false; schedule();
    };
    // The page's body as the watch starts: the cleanup lets go of it there,
    // as the editor may be gone by then (leaving for another screen takes
    // the page with it), its view no longer readable.
    const body = editor.view.dom;
    body.addEventListener("beforeinput", raise, true); document.addEventListener("pointerdown", raise, true);
    editor.on("transaction", changed); editor.on("focus", settle); editor.on("blur", settle);
    const unwatch = watchStripPanel(settle);
    // The title's focus comes and goes as the page's does.
    document.addEventListener("focusin", settle); document.addEventListener("focusout", settle);
    window.addEventListener("scroll", moved, true); window.addEventListener("resize", moved);
    window.visualViewport?.addEventListener("resize", moved); window.visualViewport?.addEventListener("scroll", moved);
    update();
    return () => {
      cancelAnimationFrame(frame); window.clearTimeout(settled); hear(null); unwatch();
      body.removeEventListener("beforeinput", raise, true); document.removeEventListener("pointerdown", raise, true);
      editor.off("transaction", changed); editor.off("focus", settle); editor.off("blur", settle);
      document.removeEventListener("focusin", settle); document.removeEventListener("focusout", settle);
      window.removeEventListener("scroll", moved, true); window.removeEventListener("resize", moved);
      window.visualViewport?.removeEventListener("resize", moved); window.visualViewport?.removeEventListener("scroll", moved);
    };
  }, [touch, editor, readOnly, suggesting.active, place]);
  // Where the tools stand while drawn, for a list opened by the line to keep
  // clear of them (phoneTools.ts).
  useLayoutEffect(() => {
    placePhoneTools(toolbar, toolbar.current && top !== null ? { top, bottom: top + toolbar.current.offsetHeight } : null);
  });
  useEffect(() => () => placePhoneTools(toolbar, null), []);
  usePhoneStripUp(phone && top !== null);
  // Chosen words' tools take a line in or out as the caret's do.
  const chosen = usePhoneChosenWords(editor, adapter, lift => {
    const at = nativeTiptapSelectionContext(editor.state);
    return at ? nativeTiptapNestingTransaction(editor.state, projectedBlocks(editor.state.doc), at.block, lift) : null;
  });
  const panel = useStripPanel();
  // A phone strip's picture opens the media sheet, which outlives the tools (the keyboard goes as it opens).
  const media = usePhoneMedia(controller, latest);
  const sheets = <>{chosen.sheet}{media.sheet}</>;
  if (!touch || top === null || adapter.readOnly || !adapter.isCurrent() || suggesting.active) return sheets;
  const title = inTitle && withTitle ? phoneTitleToolsBeside(editor.view.dom) : null;
  const words = chosenWords(title?.editor ?? editor);
  const target = title ? null : nativeTiptapSelectionContext(editor.state);
  const block = target ? adapter.graph.blocks.find(block => block.id === target.block.nativeId) : undefined;
  if (!title && !block && !words) return sheets;
  const field = title?.editor ?? editor;
  const usable = () => !editor.isDestroyed && !field.isDestroyed && adapter.isCurrent() && !adapter.readOnly && !suggesting.active;
  // A tool's list is the phone's sheet ("작업", "전환", "색"); `sheet` false,
  // the block's own menu under its line with no search (EditorBlockMenuAnchor.bare).
  function command(kind: Parameters<typeof requestEditorBlockCommand>[1], sheet = true) {
    if (!usable() || !target || !block) return;
    const source = editor.view.dom.querySelector(`[data-native-occurrence="${CSS.escape(target.block.id)}"]`) ?? editor.view.dom;
    const y = toolbar.current?.getBoundingClientRect().bottom ?? top! + 42;
    requestEditorBlockCommand(block.id, kind, sheet ? { x: 12, y, sheet: true } : { x: 12, y, bare: true }, source);
  }
  const blocks = target ? projectedBlocks(editor.state.doc) : [];
  const nest = (lift: boolean) => target ? nativeTiptapNestingTransaction(editor.state, blocks, target.block, lift) : null;
  const siblings = target ? blocks.filter(value => value.projectionParentId === target.block.projectionParentId) : [];
  const index = target ? siblings.findIndex(value => value.id === target.block.id) : -1;
  // A phone's "↑" is taken back with the caret at the start of the line the
  // moved one went past (its line above before the move), the keyboard
  // staying; a "↓" taken back keeps the caret where it was in the moved line.
  // A phone strip's "↑" on its first line and "↓" on its last stay usable
  // and leave the line where it is.
  function move(step: -1 | 1) {
    if (!usable() || !block || !siblings[index + step]) return;
    const after = siblings[index + step - (step === -1 ? 1 : 0)];
    const past = strip && step === -1 ? siblings[index - 1] : undefined;
    controller.run(() => adapter.move(block.id, block.parentId, after?.nativeId ?? null),
      past ? caretAtLineStart(editor, adapter.collaborationDocument, past.nativeId) : undefined);
    if (!strip) { lowered.current = true; place(null); }
    editor.view.focus();
  }
  // An Undo that takes back a change made from the phone's "작업" sheet (a
  // line's copy) puts the tools away as a moved line's do, the keyboard and the
  // caret it gives back staying (phoneSheetUndoCaret.ts).
  function undo() {
    const before = pageLines(editor);
    editor.commands.undo();
    if (sheetChangeTakenBack(editor, before)) { lowered.current = true; place(null); }
  }
  // "@" is typed into the line, after a space where the caret follows a
  // letter, and opens the menu a typed "@" does: closing that leaves the "@".
  function typeMention() {
    const at = nativeTiptapSelectionContext(editor.state);
    if (!at || at.field !== "text" || !editor.state.selection.empty) return;
    const before = at.text[at.start - 1];
    editor.view.dispatch(editor.state.tr.insertText(before === undefined || /\s/u.test(before) ? "@" : " @"));
  }
  // In a title the tools are a line's, but only its "@", a comment on the
  // page and the page's own undo and redo work there; the rest are dimmed.
  // In a row page's value only its "@" works (PhoneTitleTools' `value`).
  const value = Boolean(title?.value);
  const comment = value ? undefined : title?.comment();
  // A line's comment quotes its words, as its block's "댓글" does, but marks
  // none while it is written.
  function lineComment() {
    if (usable() && block) commentOnOwnBlock(adapter, block, true);
  }
  // A tool leaves the keyboard as it is, down or up: its press keeps the
  // field's focus (the tools' mousedown), gives it back only from a tool a
  // key's focus is on, and the tool acts on the next frame. Focused again in
  // the press, or its selection drawn again there, the field brought the
  // keyboard up.
  function pressTool(tool: PhoneTool, button: HTMLElement) {
    if (!field.view.hasFocus()) field.view.focus();
    requestAnimationFrame(() => { if (usable()) tool.run(button); });
  }
  // A phone's strip takes its own order (phoneStripTools.tsx); its "Aa"
  // turns it to the line's marks until typing or the caret's going elsewhere.
  const strip = phone;
  const emptyLine = givesItsPlace(target?.block.container);
  // A database's name has its "@" alone, the keyboard's beside it.
  const wide: PhoneTool[] = [
    { key: "add", icon: ToolPlusIcon, disabled: Boolean(title), run: () => requestNativePhoneMenu(editor), arrow: true },
    { key: "turn", label: t("phoneToolbar.turn"), disabled: Boolean(title), run: () => command("turn"), arrow: true },
    { key: "mention", icon: AtIcon, run: title ? title.mention : typeMention },
    ...(adapter.session ? [{ key: "comment", icon: CommentIcon, disabled: Boolean(title) && !comment,
      run: () => comment ? comment() : lineComment() }] : []),
    // A strip's picture opens the phone's media sheet, in the title too (PhoneMediaSheet).
    { key: "image", icon: ImageIcon, disabled: Boolean(title) && !strip,
      run: () => strip ? media.open(title ? null : block?.id ?? null, !title && emptyLine) : requestNativePhoneMenu(editor, "image") },
    { key: "delete", icon: Trash, disabled: Boolean(title), run: () => command("deleteToLineAbove") },
    { key: "outdent", icon: ArrowLeftToLine, group: "nest", disabled: !nest(true), run: () => { const tr = nest(true); if (tr) editor.view.dispatch(tr); } },
    { key: "indent", icon: ArrowRightToLine, group: "nest", disabled: !nest(false), run: () => { const tr = nest(false); if (tr) editor.view.dispatch(tr); } },
    // A phone strip's moves are dimmed only off a line, a wider touch screen's at the ends too.
    { key: "moveUp", icon: MoveUpIcon, group: "nest", disabled: strip ? index < 0 : index < 1, run: () => move(-1) },
    { key: "moveDown", icon: MoveDownIcon, group: "nest", disabled: index < 0 || !strip && index === siblings.length - 1, run: () => move(1) },
    { key: "undo", icon: UndoIcon, group: "history", disabled: value || !editor.can().undo(), run: undo },
    { key: "redo", icon: UndoIcon, group: "history", disabled: value || !editor.can().redo(), run: () => editor.commands.redo(), flipped: true },
    { key: "color", label: t("phoneToolbar.color"), disabled: Boolean(title), run: () => command("colorMenu"), arrow: true },
    // A wider touch screen's "더 보기" opens the block's menu under its line, its "+", "전환" and "색" their sheets.
    { key: "more", label: t("phoneToolbar.more"), disabled: Boolean(title), run: () => command("menu", strip), arrow: true },
  ];
  const shown: PhoneTool[] = words ? chosen.tools(title, strip) : title?.name ? [{ key: "mention", icon: AtIcon, run: title.mention }]
    : !strip ? wide
    : block && !title && styling === block.id ? chosen.caretTools(() => setStyling(null), () => command("colorMenu"))
    : phoneStripTools(wide, { title: Boolean(title), blockType: block?.type, textStyle: () => { if (block) setStyling(block.id); } });
  // Its "+", "전환" and "A" open their lists in the keyboard's place (stripPanelState.ts).
  const tools = strip ? withStripPanels(shown, field.view.dom, panel) : shown;
  return <>{createPortal(<div ref={toolbar} className={styles.toolbar} style={{ top }} data-native-phone-toolbar
    data-wide-touch={phone ? undefined : "true"} data-phone-strip={strip ? "" : undefined}
    data-phone-tools-field={words ? "words" : title?.name ? "name" : value ? "value" : title ? "title" : "line"}
    // iOS Safari still sends a touch's mousedown after a pointerdown held
    // back, and its focus went to the tool (2026-11-14): both are held back.
    role="toolbar" aria-label={t("phoneToolbar.ariaLabel")} onPointerDown={event => event.preventDefault()}
    onMouseDown={event => event.preventDefault()}
    onKeyDown={event => {
      // A tool's Enter/Space belongs to its button, not the page's block keys.
      event.stopPropagation();
      if (event.key === "Escape") { event.preventDefault(); field.view.dom.blur(); place(null); }
    }}>
    {/* A phone's strip goes back to its start as its tools change (StripToolsRow). */}
    <StripToolsRow tools={tools} back={strip}>
      {/* Outdent, indent and the moves share one cell, as do undo and redo. */}
      {toolCells(tools).map(cell => {
        const buttons = cell.map(tool => <button type="button" key={tool.key} data-phone-tool={tool.key} disabled={tool.disabled}
          aria-label={tool.name ?? t(`phoneToolbar.${tool.key}`)} title={tool.name ?? t(`phoneToolbar.${tool.key}`)}
          aria-pressed={tool.pressed} onClick={event => { if (usable()) pressTool(tool, event.currentTarget); }}>
          {tool.icon ? <tool.icon size={strip ? "large" : "regular"} style={tool.flipped ? { transform: "scaleX(-1)" } : undefined} /> : tool.label}
          {tool.arrow ? <ChevronDown size="small" weight="regular" className={styles.arrow} /> : null}
        </button>);
        return cell[0].group ? <div key={cell[0].group} className={styles.group} data-group={cell[0].group} role="group">{buttons}</div> : buttons;
      })}
    </StripToolsRow>
    {/* A list open in the keyboard's place turns the keyboard's cell to ⓧ, which brings the keyboard back. */}
    {strip && panel ? <button type="button" className={styles.keyboard} data-phone-tool="closePanel" aria-label={t("phoneToolbar.closePanel")}
      onClick={() => closeStripPanel(true)}><XCircleOutlineIcon size="large" /></button>
    : <button type="button" className={styles.keyboard} data-phone-tool="keyboard" aria-label={t("phoneToolbar.keyboard")}
      onClick={() => {
        // A name's caret goes with its tools: kept, they would stay.
        if (title?.name) window.getSelection()?.removeAllRanges();
        field.view.dom.blur();
        if (document.activeElement instanceof HTMLElement && toolbar.current?.contains(document.activeElement)) document.activeElement.blur();
        place(null);
      }}><KeyboardIcon size={strip ? "large" : "regular"} /></button>}
  </div>, document.body)}{sheets}</>;
}

/** The tools in the cells they are drawn in: those of one group together, each other alone. */
function toolCells<T extends { group?: string }>(tools: readonly T[]) {
  const cells: T[][] = [];
  for (const tool of tools) {
    const last = cells.at(-1);
    if (tool.group && last?.[0].group === tool.group) last.push(tool);
    else cells.push([tool]);
  }
  return cells;
}
