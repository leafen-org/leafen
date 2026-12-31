import { useRef, useState, type CSSProperties, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";
import { api } from "../../api";
import type { GraphBlock, GraphTextSpan } from "@/contentGraph";
import { Plus } from "@/icons/leafen";
import { newId } from "@/lib/ids";
import { blockItemText, blockTypeLabel } from "./blockItemLabels";
import { EquationPreview } from "./EquationPreview";
import { InlineEquationEditor } from "./InlineEquationEditor";
import { useBlockSetupRequest } from "./blockSetup";
import { requestEditorBlockSelection } from "./editorCommands";
import type { PopoverRect } from "@/lib/popoverPlacement";
import { SIMPLE_TABLE_MAX_WIDTH } from "./databaseSimpleTable";
import { ButtonBlock } from "./PageButtonBlock";
import { simpleTableColumnStyle, simpleTableColumnWidths, simpleTableWidthsAfterResize } from "./simpleTableColumns";
import { useSimpleTableColumnResize } from "./useSimpleTableColumnResize";
import { usePageWideSimpleTable } from "./usePageWideSimpleTable";
import { useSimpleTableCut } from "./useSimpleTableCut";
import { useSimpleTableAutoColumns } from "./useSimpleTableAutoColumns";
import { useSimpleTableRowsAhead } from "./useSimpleTableRowsAhead";
import { SimpleTableHandles } from "./SimpleTableHandles";
import { orderedTableRows } from "./simpleTableLinesMoved";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import emptyStyles from "./BlockEmptyPopover.module.css";
import { emptyRowMark } from "./emptyRowMarks";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { buttonRefusedWords, useButtonRefused } from "@/lib/buttonsRefused";

// A math block shows its formula, or a grey "Add a TeX equation" row when
// empty, and is edited in a panel under it:
// a click opens it, so does making the block from the "/" menu; the block
// shows what is typed as it is typed.
function EquationBlock({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  const expression = String(block.content.expression ?? "");
  const ref = useRef<HTMLDivElement>(null);
  const [editing, setEditing] = useState<PopoverRect | null>(null);
  const [typed, setTyped] = useState<string | null>(null);
  const open = () => {
    // The panel hangs from the formula's grey.
    const rect = (ref.current?.firstElementChild ?? ref.current)?.getBoundingClientRect();
    if (adapter.readOnly || !rect || editing) return;
    setEditing({ top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right, contextElement: ref.current ?? undefined });
  };
  useBlockSetupRequest(block.id, open);
  // Closed, the panel leaves the block selected, with the blocks chosen with
  // it when Enter opened it.
  const close = () => {
    setEditing(null);
    setTyped(null);
    requestEditorBlockSelection(block.id, true);
  };
  const shown = typed ?? expression;
  // The formula's box is a button: a press on
  // it is the click's and leaves the blocks' selection as it was. Selecting
  // the block on the press redrew the formula under the pointer, and the
  // click that opens the panel was lost. The block's own 8px round the box,
  // on every side, is not the button's: a press there (4px over the block's
  // foot, by its side or under its top) chooses the block and a key typed at
  // once goes nowhere. The panel, drawn elsewhere,
  // keeps its presses from the block it hangs from.
  return <div ref={ref} className={styles.equationBlock} contentEditable={false} data-editing={editing ? "true" : undefined}
    data-readonly={adapter.readOnly ? "true" : undefined}
    onMouseDown={(event: MouseEvent<HTMLDivElement>) => { if (!event.currentTarget.contains(event.target as Node)) event.stopPropagation(); }}>
    <div className={styles.equationButton} onClick={open}
      {...(adapter.readOnly ? {} : { role: "button", tabIndex: 0, onMouseDown: (event: MouseEvent<HTMLDivElement>) => event.stopPropagation(),
        onKeyDown: (event: KeyboardEvent<HTMLDivElement>) => {
          if (event.target !== event.currentTarget || !fieldEnter(event) && event.key !== " ") return;
          event.preventDefault();
          open();
        } })}>
      {/* Spaces alone are a formula of nothing, drawn blank (an API's "   "). */}
      {shown ? <EquationPreview className={styles.equationPreview} expression={shown} />
        // The empty block row, as the empty media and link blocks', marked
        // with the TeX logo rather than the "/" menu's Σ.
        : <div className={`${emptyStyles.row} ${styles.equationEmpty}`}>
          <span className={emptyStyles.rowIcon} aria-hidden="true">{emptyRowMark("equation")}</span>
          <span className={emptyStyles.rowLabel}>{blockItemText("equation.empty")}</span>
        </div>}
    </div>
    {editing ? <InlineEquationEditor anchor={editing} initial={expression} block onPreview={setTyped}
      onDone={(tex) => {
        close();
        if (tex !== expression) adapter.updateBlock(block, { expression: tex });
      }}
      onCancel={close} /> : null}
  </div>;
}

function tableCellSpans(value: unknown): GraphTextSpan[] {
  if (!Array.isArray(value)) return [];
  return value.filter((span): span is GraphTextSpan => !!span && typeof span === "object" && typeof span.text === "string");
}

type StructuredTableProps = { adapter: NativeEditorGraphAdapter; block: GraphBlock; rowsContent: ReactNode };

// A table without width — the API's Markdown can make one without rows, its
// rows then without cells — is its block's box alone, nothing drawn in it
// (16px, its rows not drawn); its rows stay in the editor's document,
// unseen.
export function StructuredTableBlock(props: StructuredTableProps) {
  if (Number(props.block.content.tableWidth) >= 1) return <SimpleTableBlock {...props} />;
  return <div className={styles.simpleTableWrap} role="region" aria-label={blockTypeLabel("table")} data-structured-table
    data-table-without-width="true"><div hidden>{props.rowsContent}</div></div>;
}

/** A press on a box that Tab stops at goes to what holds it, as one that takes no focus: it takes none while the press is given its place. */
function focusStaysWithText({ currentTarget: box }: MouseEvent<HTMLDivElement>) {
  box.removeAttribute("tabindex");
  window.setTimeout(() => box.setAttribute("tabindex", "0"));
}

function SimpleTableBlock({ adapter, block, rowsContent }: StructuredTableProps) {
  const width = Math.max(1, Math.min(SIMPLE_TABLE_MAX_WIDTH, Number(block.content.tableWidth) || 1));
  const rows = orderedTableRows(adapter.graph.blocks, block.id);
  const canvasRef = useRef<HTMLDivElement>(null);
  const scrollerRef = useRef<HTMLDivElement>(null);
  const wrapRef = useRef<HTMLDivElement>(null);
  usePageWideSimpleTable(scrollerRef);
  useSimpleTableCut(scrollerRef);
  const columnWidths = simpleTableColumnWidths(block.content, width);
  const resize = useSimpleTableColumnResize({ canvasRef, enabled: !adapter.readOnly,
    onResize: (index, columnWidth) => adapter.updateBlock(block, { columnWidths: simpleTableWidthsAfterResize(columnWidths, index, columnWidth) }) });
  const shownWidths = resize.dragging ? columnWidths.map((current, index) => index === resize.dragging!.index ? resize.dragging!.width : current) : columnWidths;
  useSimpleTableAutoColumns(wrapRef, scrollerRef, shownWidths);
  useSimpleTableRowsAhead(scrollerRef);

  function cellsFor(row: GraphBlock) {
    const raw = Array.isArray(row.content.cells) ? row.content.cells : [];
    return Array.from({ length: width }, (_, index) => tableCellSpans(raw[index]));
  }

  return <div ref={wrapRef} className={styles.simpleTableWrap} role="region" aria-label={blockTypeLabel("table")} data-structured-table
    style={simpleTableColumnStyle(shownWidths) as CSSProperties}>
    {/* Read-only, keys scroll it once Tab comes to it. A press in a cell gives the text the focus, not this box: the cell's
        caret editing, and its chosen words' toolbar and keys to a reader, whom the box itself would take them from. */}
    <div ref={scrollerRef} className={styles.simpleTableScroller} data-simple-table-scroller tabIndex={adapter.readOnly ? 0 : undefined}
      onMouseDownCapture={adapter.readOnly ? focusStaysWithText : undefined} aria-label={blockItemText("simpleTable.scrollRegion")}>
      <div ref={canvasRef} className={styles.simpleTableCanvas} {...resize.canvasProps}>
        {rowsContent}
        {resize.edge ? <div className={styles.simpleTableColumnEdge} contentEditable={false} aria-hidden="true"
          style={{ left: resize.edge.x - 1, top: resize.edge.top, height: resize.edge.height }} /> : null}
        <SimpleTableHandles adapter={adapter} block={block} rows={rows} width={width} canvasRef={canvasRef} cellsFor={cellsFor}
          onColumnsMoved={resize.follow} />
      </div>
    </div>
    {/* Its header row and column switch from its block menu; its rows and columns from their handles. */}
  </div>;
}

function LegacyTemplateBlock({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  const [executing, setExecuting] = useState(false);
  const [status, setStatus] = useState("");
  const title = adapter.text(block);
  const label = title || blockItemText("legacyTemplate.label");
  // It puts blocks on the page, which are its editors' to add, locked or not: another reader's is faded, with why.
  const refused = useButtonRefused(adapter.buttonPlace, block.id), barred = refused ? buttonRefusedWords(refused) : "";
  const unavailable = adapter.readOnly && !adapter.buttonPlace || executing || !adapter.session;

  async function executeTemplate() {
    if (unavailable || !adapter.session) return;
    if (barred) { adapter.moveContext?.onStatus?.(barred, "error"); return; }
    setExecuting(true);
    setStatus("");
    try {
      await api.executeLegacyTemplate(
        adapter.session,
        adapter.pageId,
        block.id,
        { executionId: newId() },
        adapter.signal,
      );
      if (!adapter.isCurrent()) return;
      const added = blockItemText("legacyTemplate.added");
      setStatus(added);
      adapter.moveContext?.onStatus?.(added, "success");
    } catch (error) {
      if (!adapter.isCurrent() || adapter.signal.aborted) return;
      const failed = heldRefusalReason(error) || blockItemText("legacyTemplate.failed");
      setStatus(failed);
      adapter.moveContext?.onStatus?.(failed, "error");
    } finally {
      if (adapter.isCurrent()) setExecuting(false);
    }
  }

  return <div className={styles.legacyTemplateBlock} data-legacy-template-block aria-busy={executing}>
    <button type="button" className={styles.buttonAction} disabled={unavailable} data-button-barred={barred ? "true" : undefined}
      aria-disabled={barred ? true : undefined} tabIndex={barred ? -1 : undefined} data-icon-tip={barred || undefined}
      aria-label={blockItemText("legacyTemplate.use", { label })} onClick={() => void executeTemplate()}>
      <Plus size="small" aria-hidden="true" /><span>{executing ? blockItemText("legacyTemplate.adding") : label}</span>
    </button>
    {!adapter.readOnly ? <input className={styles.legacyTemplateTitle} value={title} placeholder={blockItemText("legacyTemplate.label")}
      aria-label={blockItemText("legacyTemplate.titleInput")} disabled={executing}
      onChange={(event) => adapter.changeText(block, event.currentTarget.value)} /> : null}
    <span className={styles.legacyTemplateStatus} role="status" aria-live="polite">{status}</span>
  </div>;
}

export function SpecialBlockContent({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  if (block.type === "equation") return <EquationBlock adapter={adapter} block={block} />;
  if (block.type === "button") return <ButtonBlock adapter={adapter} block={block} />;
  if (block.type === "template") return <LegacyTemplateBlock adapter={adapter} block={block} />;
  return <div className={styles.dividerWrap}><hr className={styles.divider} /></div>;
}
