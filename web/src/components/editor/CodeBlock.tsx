import { heldMark } from "./heldControlPress";
import { Suspense, useContext, useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import type { GraphBlock } from "@/contentGraph";
import { MenuSelect } from "@/components/database/MenuSelect";
import { BLOCK_TEXT_ROOT_PREFIX } from "@/lib/blockTextEditing";
import { yTextToRichText } from "@/lib/collaborationCrdtCodec";
import type { TextSpan } from "@/lib/types";
import { useCopyNotice } from "@/lib/copyNotice";
import { usePointedByMove } from "@/lib/pointerHover";
import { rememberCodeBlockLanguage } from "@/lib/blockDefaults";
import { CodeWrapIcon, Copy, DotsHorizontal } from "@/icons/leafen";
import { blockItemText } from "./blockItemLabels";
import { codeBoxPress } from "./codeBoxPress";
import { codeLanguageOptions, codeLanguageSearchRank, PLAIN_TEXT_CODE_LANGUAGE } from "./codeLanguages";
import { openBlockToolMenu, requestEditorBlockSelection } from "./editorCommands";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { focusEditable, focusNextFrame } from "./focus";
import { heldCodeCaret, heldCodeCaretField, type HeldCodeCaret } from "./codeLanguageCaret";
import { BlockCornerHandles } from "./BlockCornerHandles";
import { MermaidDownloadTool, MermaidExpandTool, MermaidFormatTool, MermaidLightbox, mermaidFormat } from "./MermaidBlockTools";
import { staticProjectionSpans } from "./nativeTiptapGraph";
import { NativeTiptapReactContext } from "./nativeTiptapReactContext";
import { followKeptDrag } from "./nativeTiptapWidgetSelection";
import styles from "./editorStyles.generated.module.css";

// The language list: 240 wide, half the window high, 8px under its button,
// whole: over its button where only that side has room, else under it moved
// up into the window, 4.5 from its top and foot (in a 723 window a button at
// 314..338 puts it at 346..707.5, at 374..398 over it at 4.5..366, at
// 373.5..397.5 under it moved to 357.5..719).
const codeLanguageMenu = () => ({ width: 240, maxHeight: (typeof window === "undefined" ? 900 : window.innerHeight) / 2, gap: 8, whole: 4.5 });

// Without its code the block's code stays plain, as it shows while that comes.
const CodeHighlight = lazyScreen(() => import("./CodeHighlight").then(({ CodeHighlight: View }) => ({ default: View })),
  { standIn: ({ code }) => <code className="code-highlight">{code || "\u200b"}</code> });
const MermaidPreview = lazyScreen(() => import("./MermaidPreview").then(({ MermaidPreview: View }) => ({ default: View })));

// The block's text as people type it: the collaborative text when the page is
// live, the stored text otherwise.
function useCodeText(adapter: NativeEditorGraphAdapter, block: GraphBlock) {
  const document = adapter.collaborationDocument;
  const stored = (): { text: string; spans: readonly TextSpan[] } => {
    const text = adapter.text(block);
    return { text, spans: staticProjectionSpans(block.content.rich) ?? [{ text }] };
  };
  const [code, setCode] = useState(stored);
  useEffect(() => {
    if (!document) {
      setCode(stored());
      return;
    }
    const shared = document.getText(BLOCK_TEXT_ROOT_PREFIX + block.id);
    const read = () => setCode({ text: shared.toString(), spans: yTextToRichText(shared) ?? [] });
    read();
    shared.observe(read);
    return () => shared.unobserve(read);
    // Read again for its own block's text, not for a new place among its
    // siblings, which every block after a line made or pasted takes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [adapter, block.id, block.content, document]);
  return code;
}

// A code ending in a line break shows the empty line after it, as the
// editable under the copy does (the editor puts a break there), with a
// zero-width space after the break: a pre
// drops the empty line after its last break. Without it a code ending in
// empty lines rested a line short, the editable under it scrolling and its
// last line out of sight. The space is past the code's marks, so it is written
// plain, and a press on that line puts the caret there, the space skipped
// (pressedOffset).
function shownCode(text: string) {
  return text.endsWith("\n") ? `${text}\u200b` : text;
}

/** How many characters of the code, or of its colored copy, come before a press on it, or its end. */
function pressedOffset(copy: HTMLElement, x: number, y: number): number | "end" {
  const doc = copy.ownerDocument as Document & { caretPositionFromPoint?(x: number, y: number): { offsetNode: Node; offset: number } | null };
  const at = doc.caretPositionFromPoint?.(x, y) ?? null;
  const range = at ? null : doc.caretRangeFromPoint?.(x, y) ?? null;
  const node = at?.offsetNode ?? range?.startContainer, offset = at?.offset ?? range?.startOffset;
  if (!node || offset === undefined || !copy.contains(node)) return "end";
  const before = doc.createRange();
  before.setStart(copy, 0);
  before.setEnd(node, offset);
  return before.toString().replace(/\u200b/gu, "").length;
}

/**
 * A code block: on hover one group of
 * its language, copy, word wrap and the block's menu, highlighting while the
 * block is not being edited, and a diagram preview for Mermaid. The caption
 * is the block's shared caption. It shows no line numbers (a stored
 * `lineNumbers` is left alone and not drawn).
 */
export function CodeBlock({
  adapter,
  block,
  editable,
  engineFocused,
  reads = "ltr",
}: {
  adapter: NativeEditorGraphAdapter;
  block: GraphBlock;
  editable: ReactNode;
  engineFocused: boolean;
  /** The way its code reads, by its first letter (NativeTiptapTextView). */
  reads?: "ltr" | "rtl";
}) {
  const underLock = heldMark(adapter);
  const notice = useCopyNotice();
  const stored = typeof block.content.language === "string" ? block.content.language.trim() : "";
  const language = stored === PLAIN_TEXT_CODE_LANGUAGE ? "" : stored;
  const wrap = block.content.wrap === true;
  const { text: codeText, spans } = useCodeText(adapter, block);
  const isMermaid = language === "mermaid";
  const format = isMermaid ? mermaidFormat(block.content.previewFormat) : "code";
  const showsDiagram = isMermaid && format !== "code";
  // A diagram its code cannot draw has no picture to open, save or size: its tools and pills go.
  const [broken, setBroken] = useState(false);
  const drawn = showsDiagram && !broken;
  const showHighlight = !engineFocused && Boolean(language) && codeText.length > 0;
  const blockRef = useRef<HTMLDivElement>(null);
  const previewRef = useRef<HTMLDivElement>(null);
  // The colored copy and the code under it show the same part of a line too
  // long for the block: the copy comes where the code was left scrolled, and
  // each follows the other as it scrolls, as one field would. Shown from its
  // start, the copy stood beside the code left scrolled to a typed line's end,
  // the code's chosen words and marks drawn apart from it (2026-12-02).
  const codeRef = useRef<HTMLPreElement>(null);
  const highlightRef = useRef<HTMLPreElement>(null);
  useLayoutEffect(() => {
    if (showHighlight && highlightRef.current && codeRef.current) highlightRef.current.scrollLeft = codeRef.current.scrollLeft;
  }, [showHighlight]);
  // Its bar and a diagram's side grips come with the pointer moving onto the
  // block, never with the caret in its code: a block "/코드" or "/mermaid"
  // makes under a resting pointer shows them only once the pointer moves.
  // The pointer resting where the block came up shows no bar until it
  // moves; the caret in a code or Mermaid block with the pointer outside, no
  // bar or grips; the pointer over it, both. As the page
  const [pointed, pointerHandlers] = usePointedByMove();
  const engine = useContext(NativeTiptapReactContext);
  const [expanded, setExpanded] = useState(false);
  // A diagram's block is sized by its side pills, centered.
  const [draggedWidth, setDraggedWidth] = useState<number | null>(null);
  const storedWidth = typeof block.content.width === "number" ? Math.max(1, Math.min(100, block.content.width)) : undefined;
  const width = showsDiagram ? draggedWidth ?? (storedWidth && storedWidth < 100 ? storedWidth : undefined) : undefined;

  // A language chosen while the caret was in the code gives the caret back
  // where it was; in the caption, only a language that turns the block into
  // a diagram or back does, its view drawn anew — another leaves the focus on
  // the language (Python to Mermaid and Mermaid to JavaScript, a letter typed
  // after the pick goes in the caption; Plain Text and JavaScript to Python,
  // the letter goes nowhere and the language keeps its ring). Chosen with the
  // caret in another block or none, the focus stays on the language.
  const caretBeforeLanguage = useRef<HeldCodeCaret | null>(null);
  function rememberCaret() {
    caretBeforeLanguage.current = heldCodeCaret(engine?.controller.editor, block.id);
  }

  // The icon stays and a toast says "코드 복사 완료".
  function copyCode() {
    return notice(codeText, blockItemText("code.copied"));
  }

  // What a press on the code is on: its colored copy, or its own words where the page is only read.
  const pressedLines = () => adapter.readOnly ? codeRef.current : highlightRef.current ?? codeRef.current;
  const pressOf = (event: MouseEvent<HTMLElement>) => {
    const lines = pressedLines();
    return lines ? codeBoxPress(event, lines, engineFocused) : "block";
  };
  // A press on the colored copy, or in the box's room past the lines' ends
  // and under them, resumes editing the code where it was pressed, the caret
  // at the press, linked words too, which code doesn't draw as links
  // (codeHighlightPrismHtml.ts). Its bar only scrolls, the caret and the
  // chosen blocks as they were: a press there put the caret at the code's end
  // and the code jumped to it. The room round what scrolls chooses the block
  // (BlockFrame), the right button's press there nothing, as one on its words:
  // the browser's own menu opens on both.
  function pressBox(event: MouseEvent<HTMLDivElement>) {
    if ((event.target as HTMLElement).closest('[data-rt-editable="true"]')) return;
    const press = pressOf(event);
    if (press === "block" && event.button === 0) return;
    // BlockFrame would choose the block after this.
    event.stopPropagation();
    if (press === "block") return;
    // The bar scrolls all the same; let be, its press gave the page's text the focus.
    if (press === "bar") event.preventDefault();
    if (press === "bar" || adapter.readOnly) return;
    // With the caret already in the code, Shift takes its words up to the press, and two or three presses the word or
    // line there, as the browser does beside any text.
    if (engineFocused && (event.shiftKey || event.detail > 1)) return;
    event.preventDefault();
    const lines = pressedLines();
    const placed = lines && focusEditable(block.id, pressedOffset(lines, press.x, press.y));
    if (placed && event.button === 0 && engine) followKeptDrag(engine.controller.editor.view);
  }

  return (
    <div
      ref={blockRef}
      className={styles.codeBlock}
      data-wrap={wrap ? "true" : undefined}
      data-highlighted={language ? "true" : undefined}
      data-mermaid-format-shown={isMermaid ? format : undefined}
      data-resizing={draggedWidth !== null ? "true" : undefined}
      data-pointed={pointed ? "true" : undefined} {...pointerHandlers}
      style={width ? { width: `${width}%`, marginInline: "auto" } : undefined}
    >
      {/* Its language, copy, wrap and "⋯" read left to right in every block,
          at its top end: the top left of one whose code reads from the right. */}
      <div className={styles.codeToolbar} data-press-to-block={underLock} contentEditable={false} role="toolbar" aria-label={blockItemText("code.toolbar")} dir="ltr"
        data-code-reads={reads}>
        <span className={styles.codeLanguageHold} onPointerDownCapture={rememberCaret}>
        <MenuSelect
          className={styles.codeLanguageSelect}
          buttonClassName={styles.codeLanguageButton}
          backdropClassName={styles.editorSelectBackdrop}
          optionClassName={styles.codeLanguageOption}
          menuSize={codeLanguageMenu()}
          settingsList
          ariaLabel={blockItemText("code.language")}
          value={stored || PLAIN_TEXT_CODE_LANGUAGE}
          disabled={adapter.readOnly}
          options={codeLanguageOptions(blockItemText, stored)}
          search={{
            ariaLabel: blockItemText("code.searchLanguage"),
            placeholder: blockItemText("code.searchLanguage"),
            noResultsLabel: blockItemText("code.noLanguage"),
            rank: codeLanguageSearchRank,
          }}
          onChange={(next) => {
            adapter.updateBlock(block, { language: next });
            rememberCodeBlockLanguage(next);
            const held = caretBeforeLanguage.current;
            caretBeforeLanguage.current = null;
            if (held && (held.field !== "caption" || (next === "mermaid") !== isMermaid)) focusNextFrame(() => {
              const field = heldCodeCaretField(engine?.controller.editor, held);
              return field ? { field, position: held.at } : null;
            });
          }}
        />
        </span>
        <span className={styles.codeToolbarDivider} aria-hidden="true" />
        {isMermaid ? <MermaidFormatTool format={format} buttonClassName={styles.codeOption} disabled={adapter.readOnly}
          onChange={(next) => adapter.updateBlock(block, { previewFormat: next })} /> : null}
        {drawn ? <>
          <MermaidExpandTool buttonClassName={styles.codeOption} onExpand={() => setExpanded(true)} />
          <MermaidDownloadTool buttonClassName={styles.codeOption} previewRef={previewRef} />
        </> : null}
        <button type="button" className={styles.codeOption} data-code-copy aria-label={blockItemText("code.copy")}
          data-icon-tip={blockItemText("code.tips.copy")} data-tip-side="top" onClick={() => void copyCode()}>
          <Copy size="small" aria-hidden="true" />
        </button>
        <button
          type="button"
          className={styles.codeOption}
          data-code-wrap
          aria-label={blockItemText("code.toggleWrap")}
          aria-pressed={wrap}
          data-active={wrap ? "true" : undefined}
          data-icon-tip={blockItemText("code.wrap")}
          data-tip-side="top"
          disabled={adapter.readOnly}
          onClick={() => adapter.updateBlock(block, { wrap: !wrap })}
        >
          <CodeWrapIcon size="small" aria-hidden="true" />
        </button>
        {/* On a locked page it opens the block's short menu (ReadOnlyBlockHandle) for someone who could unlock it. */}
        {adapter.readOnly && underLock === undefined ? null : (
          <button type="button" className={styles.codeOption} aria-label={blockItemText("code.blockMenu")}
            data-icon-tip={blockItemText("code.tips.more")} data-tip-side="top"
            onClick={(event) => openBlockToolMenu(block.id, event)}>
            <DotsHorizontal size="small" aria-hidden="true" />
          </button>
        )}
      </div>
      {/* Code isn't spell-checked: its
          text and the colored copy over it sit in the editor's editable area. */}
      <div
        className={styles.codeBody}
        data-press-to-block={underLock}
        data-hidden={format === "preview" ? "true" : undefined}
        spellCheck={false}
        onMouseDown={pressBox}
        // In the room round its lines the browser's own menu opens, as on its words.
        onContextMenu={(event) => { if (event.target === event.currentTarget) event.stopPropagation(); }}
        // A drag over the colored words, or from the room beside them, chooses the code's: it doesn't start the page's
        // selection of blocks. A page only read starts none, and lets go of its chosen blocks by a press here as anywhere.
        onPointerDown={(event) => {
          if (!adapter.readOnly && event.button === 0 && !(event.target as HTMLElement).closest('[data-rt-editable="true"]') && pressOf(event) !== "block") event.stopPropagation();
        }}
      >
        <div className={styles.codeStack}>
          <pre ref={codeRef} className={styles.code} data-hidden={showHighlight ? "true" : undefined}
            onScroll={(event) => { if (highlightRef.current) highlightRef.current.scrollLeft = event.currentTarget.scrollLeft; }}>{editable}</pre>
          {showHighlight ? (
            <pre
              ref={highlightRef}
              onScroll={(event) => { if (codeRef.current) codeRef.current.scrollLeft = event.currentTarget.scrollLeft; }}
              className={`${styles.codeHighlighted} ${styles.richMarks}`}
              aria-hidden="true"
              data-code-highlight
              data-read={adapter.readOnly ? "" : undefined}
            >
              <Suspense fallback={<code className="code-highlight">{shownCode(codeText)}</code>}>
                <CodeHighlight code={shownCode(codeText)} spans={spans} language={language} />
              </Suspense>
            </pre>
          ) : null}
        </div>
      </div>
      {showsDiagram ? (
        // A press on the diagram is its large view's alone: it puts no caret in the code nor chooses it, so
        // closing the view gives the focus back to nothing (its Escape then a letter goes nowhere; on a phone no
        // caret, keyboard or tool strip). Here the editor took the press first — the code chosen whole, and the
        // letter typed after the view's Escape replaced it; on a phone the caret at its end, the keyboard and the
        // caret's tool strip up. Nor does it choose the block: one chosen before is let go (after its Escape no
        // block chosen, with the caret in a line before or a block chosen before, and a letter typed goes
        // nowhere); the block's own press (BlockFrame) chose it, left chosen after. So the press stops at this
        // capture: neither the editor nor the block hears it.
        // A node a `click` line links (its link taken out, MermaidPreview) chooses the block instead (no large
        // view, the tab staying on the page).
        <div ref={previewRef} data-mermaid-preview data-format={format} contentEditable={false}
          onMouseDownCapture={(event) => {
            const pressed = event.target as Element;
            if (!pressed.closest?.("svg")) return;
            event.preventDefault();
            if (pressed.closest("a")) {
              if (event.button === 0) requestEditorBlockSelection(block.id, false, event.currentTarget);
              return;
            }
            event.stopPropagation();
            if (event.button === 0) engine?.setSelection((current) => current.size ? new Set() : current);
          }}
          onClick={(event) => {
            const pressed = event.target as Element;
            if (pressed.closest?.("svg a")) event.preventDefault();
            else if (pressed.closest?.("svg")) setExpanded(true);
          }}>
          <Suspense
            fallback={(
              <div className={styles.mermaidPreview} contentEditable={false} role="img" aria-label={blockItemText("code.diagramPreview")}>
                <div className={styles.mermaidEmpty}>{blockItemText("code.diagramPreview")}</div>
              </div>
            )}
          >
            <MermaidPreview source={codeText} blockId={block.id} onBroken={setBroken} />
          </Suspense>
        </div>
      ) : null}
      {drawn && !adapter.readOnly ? <BlockCornerHandles kind="video" figureRef={blockRef} boxRef={blockRef} grips="sides"
        onSize={(size) => setDraggedWidth(size.width)} onEnd={(size) => {
          setDraggedWidth(null);
          if (size && size.width !== (storedWidth ?? 100)) adapter.updateBlock(block, { width: size.width });
        }} /> : null}
      {expanded ? <MermaidLightbox previewRef={previewRef} onClose={() => setExpanded(false)} /> : null}
    </div>
  );
}
