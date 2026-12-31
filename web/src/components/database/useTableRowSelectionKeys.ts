import { useEffect, useRef, type Dispatch, type RefObject, type SetStateAction } from "react";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import { chooseAllInView, choiceKeyFromControl, choiceStep, controlTakingRowsEnter, itemOver, keepsViewChoice, PRESSED_LINK, useViewChoiceStart, VIEW_CHOICE_KEEPING_PRESS, type ChoiceEnds } from "./viewChoiceSteps";
import { useViewChoiceJoin } from "./viewChoiceJoin";
import { holdChosenCell } from "./chosenCellHeld";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useChoiceLetGo } from "@/lib/carriedChoice";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { windowedLines } from "@/lib/useWindowedRows";
import { routeOverlayKeyDown } from "@/lib/overlayLayer";
import { escapeForWindowOver } from "./viewWindowEscape";
import { useViewChoicePaste } from "./viewChoicePaste";
import { usePeekSetsChoiceAside } from "@/lib/peekSetsChoiceAside";
import { rowMenuLineKey, type RowMenuLine } from "./rowMenuByKey";
import { chooseTitlesOfRows } from "./rowsOrCells";
import { chosenBeside, useOneViewChosen } from "./oneViewChosen";

type SelectionKey = Pick<globalThis.KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "shiftKey" | "altKey"
  | "defaultPrevented" | "target" | "preventDefault" | "stopPropagation">;

/**
 * The keys of a table's selected rows. ⌘D duplicates them, ⌘C copies them, ⌘/
 * opens their menu, the keys that menu's lines show do those lines
 * (rowMenuLineKey) and Delete moves them to the trash, unless a field is being
 * typed in. ↑ ↓ choose the row before the first selected or after the last,
 * Shift with them stretching the selection from where it began, past an inline
 * table's first or last row on to its page's blocks — joined to them going down
 * (viewChoiceJoin.ts), the page taking the keys while they are, and start it
 * with none selected — the card views' rule (viewChoiceSteps.ts). Enter chooses
 * the rows' title cells in place of the rows (chooseTitlesOfRows), and Escape
 * there chooses the rows again. Escape lets the rows go, focus staying where it is, and goes on to
 * the layer on top as from the page: a side peek beside them, or holding them,
 * closes with it. Focus can be left on the page itself, as when a picker from
 * the selection bar closes or Escape turns chosen cells into their rows; the
 * keys still act on them there, and on a control of the view's that keeps them
 * chosen (choiceKeyFromControl: the toolbar's "필터" a filter's Escape gave the
 * focus back to), Enter there doing that control's own as well
 * (controlTakingRowsEnter), and a plain press anywhere but the rows' own
 * controls, or a press that keeps a view's choice (keepsViewChoice: a toolbar
 * control that opens a window, a menu over the rows), lets them go, as pressing
 * a cell or the page does. ⌘A chooses every line the table shows,
 * drawn or not, or hands the key to the page around an inline one, the focus
 * staying where it is (chooseAllInView). Gives back the table's own keydown,
 * and whether the rows are joined to the page's blocks, when the selection bar
 * stays away.
 */
export function useTableRowSelectionKeys({ root, readOnly, selectedRows, setSelectedRows, stretchFrom, onDuplicate, onCopy, onMenu, onMenuLine, onTrash }: {
  root: RefObject<HTMLDivElement | null>;
  readOnly: boolean;
  selectedRows: ReadonlySet<string>;
  setSelectedRows: Dispatch<SetStateAction<ReadonlySet<string>>>;
  /** The line Shift and a press stretch the choice from: none once another view's choice lets these go. */
  stretchFrom: { current: string | null };
  onDuplicate(): void;
  /** Copies the chosen rows, as cut ones for ⌘X (rowPagesClipboard). */
  onCopy(cut?: boolean): void;
  onMenu(): void;
  /** Does one line of that menu, as its key does with the menu shut. */
  onMenuLine(line: RowMenuLine): void;
  onTrash(): void;
}) {
  const ends = useRef<ChoiceEnds | null>(null);
  // Rows' lines in the order shown, each once: a grouped table's row under several groups has one in each (viewGroupLines.ts).
  const order = () => [...new Set(Array.from(root.current?.querySelectorAll<HTMLElement>("[data-table-line]") ?? [])
    .filter((row) => !row.closest("[inert]")).map((row) => row.dataset.tableLine ?? ""))].filter(Boolean);
  const rowOf = (line: string) => root.current?.querySelector<HTMLElement>(`[data-table-line="${CSS.escape(line)}"]`);
  // A row the keys reach is shown, the keys following on the page.
  const choose = (rowIds: string[], next: ChoiceEnds) => {
    ends.current = next;
    setSelectedRows(new Set(rowIds));
    rowOf(next.head)?.scrollIntoView({ block: "nearest" });
    // A title cell holding the focus for its row keeps it, ringed (chosenItemFocus.ts).
    const active = document.activeElement;
    if (active instanceof HTMLElement && root.current && (root.current.contains(active) || active.contains(root.current)) && !rowHoldsCellFocus(active)) active.blur();
  };
  // Every line it shows, those a long table leaves undrawn too (useWindowedRows `lines`).
  const chooseAll = () => { ends.current = null; setSelectedRows(new Set(windowedLines(root.current) ?? order())); };
  const ownPage = useDatabaseOwnPage();
  // The row the choice ended on: Escape and a view tab's press let it go there.
  const head = () => ends.current && selectedRows.has(ends.current.head) ? ends.current.head : [...selectedRows][0];
  const start = useViewChoiceStart({ root, order, empty: !selectedRows.size, ownPage, enabled: !readOnly, chooseAll, head,
    choose: (rowId) => choose([rowId], { anchor: rowId, head: rowId }) });
  const letGo = () => {
    start.escaped(head());
    setSelectedRows(new Set());
  };
  useEffect(() => { if (!selectedRows.size) ends.current = null; }, [selectedRows]);
  const join = useViewChoiceJoin({ root, order, chosen: selectedRows, ends, clear: () => setSelectedRows(new Set()), trash: onTrash,
    take: (rowIds, next, own) => { if (own) choose(rowIds, next); else { ends.current = next; setSelectedRows(new Set(rowIds)); rowOf(next.head)?.scrollIntoView({ block: "nearest" }); } } });
  // A drag of them given up with Escape lets them go as Escape does (carriedChoice.ts).
  useChoiceLetGo(() => { if (selectedRows.size) letGo(); });
  // A paste of blocks with them chosen goes on the page after the database (viewChoicePaste.ts).
  useViewChoicePaste(root, !readOnly && selectedRows.size > 0, () => setSelectedRows(new Set()));
  // A peek opened beside or over the table sets them aside while it is open (peekSetsChoiceAside.ts).
  usePeekSetsChoiceAside(root, () => selectedRows, setSelectedRows,
    (line) => !chosenBeside(root.current) && (windowedLines(root.current) ?? order()).includes(line));
  // Rows chosen in another view on the page let these go, and these those (oneViewChosen.ts).
  useOneViewChosen(root, selectedRows, () => { stretchFrom.current = null; setSelectedRows(new Set()); });

  // Sent to the trash, they leave ↑ and ↓ the row over them.
  const trash = () => { start.escaped(itemOver(order(), selectedRows)); onTrash(); };
  function step(event: SelectionKey) {
    const down = event.key === "ArrowDown";
    const next = choiceStep(order(), selectedRows, ends.current, down, event.shiftKey);
    if (next === "out") join.out(down, event.shiftKey);
    else if (next) choose(next.ids, next.ends);
  }
  // Enter: the rows' title cells, the topmost one's chosen as a press would
  // choose it, or, a long table leaving that row undrawn, the row the choice
  // ended on; from a control that keeps the view's choice, that cell alone,
  // held while the ring stays there (holdChosenCell).
  function enter(from: Element) {
    const lines = (windowedLines(root.current) ?? order()).filter((line) => selectedRows.has(line));
    const title = (line: string | undefined) => line ? rowOf(line)?.querySelector<HTMLElement>("[data-table-cell][data-title]")
      ?? rowOf(line)?.querySelector<HTMLElement>("[data-table-cell]") : null;
    const first = title(lines[0]), cell = first ?? title(head());
    if (!cell) return;
    setSelectedRows(new Set());
    if (from.closest(VIEW_CHOICE_KEEPING_PRESS)) holdChosenCell(cell);
    else chooseTitlesOfRows(cell, first ? lines : []);
  }
  function keyDown(event: SelectionKey) {
    const target = event.target as HTMLElement;
    if (readOnly || !selectedRows.size || join.joinedNow() || event.defaultPrevented || event.altKey || target.isContentEditable
      || target.matches("textarea, select, input:not([type=checkbox])")) return;
    const command = primaryModifier(event), key = chordLetter(event), line = rowMenuLineKey(event, selectedRows.size);
    // A cell with focus keeps its own arrows and Enter.
    const onCell = Boolean(target.closest?.("[data-table-cell]")) && !rowHoldsCellFocus(target);
    if (command && !event.shiftKey && key === "a" && (!onCell || target.matches(PRESSED_LINK))) chooseAllInView(root.current, ownPage, chooseAll, () => setSelectedRows(new Set()));
    else if (command && !event.shiftKey && key === "d") onDuplicate();
    else if (command && !event.shiftKey && key === "c") onCopy();
    // ⌘X copies them as cut and moves them to the trash, one ⌘Z bringing them back chosen.
    else if (command && !event.shiftKey && key === "x") { onCopy(true); trash(); }
    // ⌘/ opens several rows' menu as the bar's "⋯" does, one row's page item
    // menu (TableView).
    else if (command && !event.shiftKey && key === "/") onMenu();
    else if (line) onMenuLine(line);
    else if (!command && !event.shiftKey && (event.key === "Delete" || event.key === "Backspace")) trash();
    else if (!command && !onCell && (event.key === "ArrowDown" || event.key === "ArrowUp")) step(event);
    else if (!command && !onCell && !event.shiftKey && fieldEnter(event)) enter(target);
    // A picker open over them, drawn elsewhere in the page, keeps its Escape: it closes only the picker, as does a
    // window open over the view wherever the focus is (viewWindowEscape.ts). One from them goes on to the layer on
    // top as from the page, unprevented yet.
    else if (!command && !event.shiftKey && event.key === "Escape" && root.current?.contains(event.target as Node)
      && !escapeForWindowOver(root.current, event)) { letGo(); routeOverlayKeyDown(event); }
    else return;
    event.preventDefault();
    event.stopPropagation();
  }
  const keys = useRef(keyDown);
  keys.current = keyDown;
  const anySelected = selectedRows.size > 0;
  useEffect(() => {
    if (!anySelected) return;
    const onPage = () => !document.activeElement || document.activeElement === document.body;
    // ↑ ↓ from the page go to the rows before the page's own blocks hear them, and a key of their menu's lines before
    // the page's own does (⌘⇧P, which moves the page).
    const onArrow = (event: globalThis.KeyboardEvent) => {
      if (imeComposing(event)) return;
      if ((event.key === "ArrowDown" || event.key === "ArrowUp") && onPage()) keys.current(event);
      else if (rowMenuLineKey(event, 1) && (onPage() || choiceKeyFromControl(event.target, event.key, root.current))) keys.current(event);
    };
    const onKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.defaultPrevented || imeComposing(event)) return;
      // Enter on such a control is the rows' and its own both: the title cell
      // held first, the window the control opens giving the focus back to the
      // control as it closes, the cell still chosen and taking the keys.
      const control = controlTakingRowsEnter(event, root.current);
      if (control) {
        keys.current(event);
        event.preventDefault();
        control.click();
        return;
      }
      if (event.key !== "Escape" && (onPage() || choiceKeyFromControl(event.target, event.key, root.current))) keys.current(event);
    };
    // Escape from there lets them go before a layer on top hears it, the document's turn coming before the window's
    // (overlayLayer.ts): a side peek closes with them; a picker holding the focus keeps its own, and a window open
    // over the view takes it alone (viewWindowEscape.ts).
    const onEscape = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape" && !event.defaultPrevented && !imeComposing(event) && onPage() && !join.joinedNow() && !escapeForWindowOver(root.current, event)) letGoNow.current();
    };
    const onPointerDown = (event: globalThis.PointerEvent) => {
      if (event.button !== 0 || event.shiftKey || event.metaKey || event.ctrlKey || !(event.target instanceof Element)) return;
      // A head's box is the rows' own too: let go here, every row would be
      // chosen again by the box's own change, which reads none chosen.
      if (event.target.closest("[data-table-selection-bar], [data-table-row-select], [data-table-select-all], [data-row-menu-handle]")
        || keepsViewChoice(event.target)) return;
      setSelectedRows(new Set());
    };
    document.addEventListener("keydown", onArrow, true);
    window.addEventListener("keydown", onKeyDown);
    document.addEventListener("keydown", onEscape);
    window.addEventListener("pointerdown", onPointerDown, true);
    return () => {
      document.removeEventListener("keydown", onArrow, true);
      window.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("keydown", onEscape);
      window.removeEventListener("pointerdown", onPointerDown, true);
    };
  }, [anySelected, root, setSelectedRows]);
  const letGoNow = useRef(letGo);
  letGoNow.current = letGo;
  return { keyDown, joined: join.joined };
}
