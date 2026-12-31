import { SwitchMark } from "@/components/Switch";
import { startTransition, useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { formulaSavedResult, type FormulaSavedResult } from "./formulaSavedResult";
import { useTranslation } from "react-i18next";
import type { DbProperty, Page } from "@/lib/types";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, popoverPlacementStyle, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { CheckIcon, ChevronDown, FileText } from "@/components/icons";
import { RoundCloseIcon } from "@/icons/leafen";
import { QuestionCircleIcon } from "@/icons/leafen/automationIcons";
import { RichTextCellText } from "./RichTextCellText";
import { formulaReadsHidden, withFormulaClosedReads } from "./formulaClosedReads";
import { formulaEditorPieces, formulaUnderlined, useFormulaPreviewRows } from "./formulaEditorPieces";
import { formulaNameProblems, formulaNamedProblems } from "./formulaDraftProblems";
import { evaluateFormulaRun, formulaDisplay, formulaItemText, type FormulaBounds } from "./formula";
import { FormulaDebugValue } from "./FormulaDebugValue";
import { formulaEmptyCallEnd, formulaEmptyValueCalls } from "./formulaEmptyCalls";
import { formulaUnknownTypeCalls } from "./formulaUnknownCalls";
import { FORMULA_SHOWN_LINES, formulaSyntaxProblems } from "./formulaSyntaxProblems";
import {
  formulaInsert,
  formulaListItemType,
  formulaLoneListItems,
  formulaProblemPlace,
  formulaPropertyChoices,
  formulaTypeProblemsOf,
  formulaResultEmpty,
  formulaResultType,
  formulaShownOffset,
  formulaStaticResult,
  formulaStaticResultType,
  formulaSuggestions,
  formulaWordAt,
  type FormulaProblem,
  type FormulaScopeName,
} from "./formulaEditorModel";
import { FormulaEditorHelper, formulaHelperItemText, type FormulaHelperItem } from "./FormulaEditorHelper";
import { FormulaPreviewRowSheet } from "./FormulaPreviewRowSheet";
import { formulaEnclosingCall } from "./formulaHelperContext";
import { FOOT_PLACEMENT } from "./PropertyCellMenu";
import { FormulaInput, type FormulaInputHandle } from "./FormulaInput";
import { useFormulaDraft } from "./useFormulaDraft";
import { useFormulaDraftReads } from "./formulaDraftReads";
import { ComputedWaitMark } from "./ComputedWaitMark";
import codeStyles from "./FormulaCode.module.css";
import styles from "./FormulaEditor.module.css";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { pickerWindowBox, pickerWindowLine, usePickerWindow } from "@/lib/usePickerWindow";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { plainTitleOf } from "@/lib/closedMentions";
import { deviceValue, storeDeviceValue } from "@/lib/browserStorage";
import { fieldFocusOnOpen, phoneScreen, touchScreen } from "@/lib/screenKind";
import { PhoneSheet, usePhoneSheetHead } from "@/components/shell/PhoneSheet";
import phoneStyles from "./FormulaEditorPhone.module.css";
import touchStyles from "./FormulaEditorTouch.module.css";
import { formulaEditorKey } from "./formulaEditorKeys";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { GuideHelpButton } from "@/components/GuideHelp";

// The formula editor, opened from a formula cell or its property: the formula with its tokens
// coloured and its properties as chips, its result for a chosen page with the result's type — in
// debug mode each value with its type — what keeps it from being read and where, and help with the
// properties, operators and functions to write. Closing it keeps the formula as written, a wrong one
// too; "Discard all changes" goes back to the formula it opened with. A formula that runs with names
// of its own — an automation's — has no page to preview it on: it says only whether it
// reads and of what type it is. Its head has no ✕ but a blue "완료", and once the formula changes "모든
// 변경 사항 취소" and a blue "저장", which keeps it and closes the editor — or, from Σ in a value window's
// words, leaves it open with "완료" again; Escape keeps it as it closes. On a phone it is a sheet the
// whole screen high, its suggestions alone across it (FormulaEditorHelper `phone`): of its own from a
// value, over a property's "속성 편집" sheet as a whole sheet with its grip. A touch screen wider than a
// phone's opens the phone's editor from a value or a cell in the window in the screen's middle over a middle
// window's shade, its suggestions alone across it as the window's menu rows (FormulaEditorHelper `window`), and
// from "속성 편집 › 수식 편집" as the phone's whole sheet with its grip, in the screen's middle as its sheets are.

const NO_NAMES: readonly FormulaScopeName[] = [];
// Debug mode stays as it was last left on this browser, for whoever uses it:
// reopened or reloaded it is as it was, another device starts with it off,
// kept in the browser's storage ("formulas_show_structure").
const DEBUG_MODE_KEY = "leafen:formula-debug-mode";
const ROW_PLACEMENT = { gap: 0, align: "end", alignFallback: true, whole: true } as const;

export function FormulaEditorDialog({ prop, props, pagesById, readRows, propsByDb, bounds, rowId, anchor, above = false, fromRow = false,
  fresh = false, keepOpen = false, names = NO_NAMES, pageless = false, resultProblem, onSave, onClose }: {
  prop: DbProperty;
  props: DbProperty[];
  pagesById: Record<string, Page>;
  /** Asks for the database's pages as its preview's list of them opens, where they aren't read (useFormulaPreviewRows). */
  readRows?: () => void;
  propsByDb?: Record<string, DbProperty[]>;
  bounds: FormulaBounds;
  rowId?: string;
  /**
   * What it hangs from: the foot of a cell's value where a cell opens it (PropertyCellMenu.tsx `valueCellFoot`), or
   * the value an automation sets — a page line's field, a card, the value window.
   */
  anchor?: PopoverRect | null;
  /** Over its anchor rather than under it, as from a value window's "Σ 사용자 지정 수식 작성 ›". */
  above?: boolean;
  /**
   * Its anchor is a property's "수식 편집" row: it hangs under the row, its end on the row's end, as from a
   * column's "속성 편집 › 수식 편집".
   */
  fromRow?: boolean;
  /**
   * What it opens with isn't the value yet — the words of a page line Σ makes a formula — so closing keeps it
   * unchanged too, as "완료" makes `"12"` the line's formula.
   */
  fresh?: boolean;
  /**
   * An automation's "저장" keeps it open, "완료" again, as from Σ in a value window's words; from a card,
   * a page line, the value window's "Σ … ›" line or a variable it saves and closes.
   */
  keepOpen?: boolean;
  /** Names the formula may use where it runs, as an automation's message (formulaEditorModel.ts). */
  names?: readonly FormulaScopeName[];
  /** Run with no page, as a scheduled automation's: it offers no property nor page field, its names alone. */
  pageless?: boolean;
  /** What it gives that where it sets a value can't take, as an automation's date a number (automationValueTypes.ts). */
  resultProblem?: (formula: string) => FormulaProblem | null;
  /** The formula and what it gives as saved (formulaSavedResult), which a property keeps with it. */
  onSave: (formula: string, result: FormulaSavedResult) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation(["formulaEditor", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const inputRef = useRef<FormulaInputHandle>(null), caretRef = useRef<HTMLElement>(null);
  const helperKeys = useRef<((event: KeyboardEvent) => void) | null>(null);
  const setHelperKeys = useCallback((handler: ((event: KeyboardEvent) => void) | null) => { helperKeys.current = handler; }, []);
  const previewMenu = useRef<HTMLDivElement>(null), previewList = useRef<HTMLDivElement>(null), previewInput = useRef<HTMLInputElement>(null);
  const pickerRef = useRef<HTMLButtonElement>(null);
  const saved = prop.config?.formula ?? "";
  const { kept, draft, setDraft, keepDraft, noteUnchangedStep } = useFormulaDraft(saved);
  const [cursor, setCursor] = useState(saved.length);
  const [helperOpen, setHelperOpen] = useState(true);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [previewRowId, setPreviewRowId] = useState(rowId);
  const [debug, setDebug] = useState(() => deviceValue(DEBUG_MODE_KEY) === "true");
  const [phone] = useState(phoneScreen);
  const [wideTouch] = useState(() => touchScreen() && !phoneScreen());
  const overSheet = usePhoneSheetHead(null);
  // A wider touch screen's editor from a property's "수식 편집" row is the phone's sheet over a sheet, in the screen's
  // middle as its sheets are; from a value or a cell it is the window in the screen's middle.
  const sheet = phone || (wideTouch && fromRow);
  const grouped = overSheet || (wideTouch && fromRow);
  const touchWindow = wideTouch && !fromRow;

  const { row, rows } = useFormulaPreviewRows(pagesById, prop.databaseId, { openedOn: rowId, chosen: previewRowId, listed: pickerOpen, readRows });
  const draftProp = useMemo(() => ({ ...prop, config: { ...prop.config, formula: draft } }), [prop, draft]);
  const reads = useFormulaDraftReads({ draft: draftProp, row, pagesById, propsByDb, bounds: bounds.rollup });
  // What its names are read among: what is closed to its reader is there as such (formulaClosedReads.ts).
  const read = useMemo(() => withFormulaClosedReads(prop, props, reads.propsByDb, t("closedProperty")), [prop, props, reads.propsByDb, t]);

  // What keeps it from being read, after the problems of what it reads (formulaSyntaxProblems.ts).
  const reading = useMemo(() => formulaSyntaxProblems(draft), [draft]), syntax = reading.problems.length > 0;
  const warnings = useMemo(() => formulaNameProblems(draft, read.props, bounds, new Set(names.map((name) => name.name)), reading),
    [draft, read, bounds, names, reading]);
  // Values whose types don't fit are named, among the names it doesn't know.
  const typeProblems = useMemo(() => reading.alone ? [] : formulaTypeProblemsOf(draft, read.props, read.propsByDb, names), [draft, read, names, reading]);
  // Read, it may still give what its value can't take, over the whole formula.
  const result = useMemo(() => syntax || !draft.trim() ? null : resultProblem?.(draft) ?? null, [draft, syntax, resultProblem]);
  const preview = useMemo(() => {
    if (!row || syntax || typeProblems.length || !draft.trim() || reads.waits) return null;
    try {
      // Reading what is hidden from its reader, it is empty for them, as its value is once kept.
      if (formulaReadsHidden(draftProp, row, props, reads.propsByDb)) return { value: "", run: null, own: false, display: formulaDisplay(row, draftProp, bounds, "", () => "") };
      // Its own name reads the property as saved, as the preview does.
      const { value, run, own } = evaluateFormulaRun({ row, prop: { ...draftProp, id: `${prop.id}\u0000draft` }, props, pagesById: reads.pagesById, propsByDb: reads.propsByDb, bounds });
      return { value, run, own, display: formulaDisplay(row, draftProp, bounds, untitledPageDisplayTitle("page"), () => value) };
    } catch {
      return null;
    }
  }, [row, syntax, typeProblems, draft, draftProp, props, reads.pagesById, reads.propsByDb, reads.waits, bounds, t]);
  const waits = reads.waits && !syntax && !typeProblems.length;
  // A prop("Name") naming a property or page field is written as a chip, a page's too (formulaEditorPieces.ts).
  const piecesOf = (text: string) => formulaEditorPieces(text, read.props, names, read.propsByDb);
  const unpreviewed = names.length > 0;
  const pieces = useMemo(() => piecesOf(draft), [draft, read, names]);
  // Where the problem is is written after its words, as "[start,end]", counting a chip as one
  // letter. Every problem is underlined in the formula, the first three on their lines (FORMULA_SHOWN_LINES).
  // What kept it from working out on the previewed page, named as the
  // preview names it in red with its place, when nothing else is named
  // (formulaRunError.ts); one of a formula it reads keeps that formula's place.
  const run = useMemo((): FormulaProblem | null => {
    if (!preview?.run) return null;
    const lead = preview.own ? draft.length - draft.trimStart().length : 0;
    const at = (offset: number | undefined) => offset === undefined ? undefined : offset + lead;
    return { key: preview.run.key, values: preview.run.values, start: at(preview.run.start), end: at(preview.run.end), raw: !preview.own };
  }, [preview, draft]);
  const problems = useMemo(() => {
    const named = formulaNamedProblems({ reading, names: warnings, types: typeProblems, result, draft, ...read });
    return !named.length && run ? [run] : named;
  }, [reading, warnings, typeProblems, result, run, draft, read]);
  const problem = problems[0] ?? null;
  const shown = (offset: number | undefined) => offset === undefined ? undefined : formulaShownOffset(pieces, offset);
  // In debug mode a result comes with a line under it, in amber, for each call
  // given a value whose type can't be known where it takes one type
  // (formulaUnknownCalls.ts), else for each call given a value that may be
  // empty (formulaEmptyCalls.ts), its place marked too. The first show under
  // the formula's problems too, after their red lines, where the second, which
  // a result gives, don't. A help "?"'s room is kept.
  const knownNames = useMemo(() => new Set(names.map((name) => name.name)), [names]);
  const emptyCalls = useMemo((): { start: number; end: number; warning: true; line: string; kind: string }[] => {
    if (!debug || (!preview && !problems.length)) return [];
    const unknown = formulaUnknownTypeCalls(draft, read.props, knownNames);
    if (unknown.length) {
      return unknown.map((call) => ({ start: call.start, end: call.kind === "target" ? call.end : formulaEmptyCallEnd(draft, pieces, call.end),
        warning: true, kind: call.kind === "target" ? "unknownTarget" : "unknownArgument",
        line: t(call.kind === "target" ? "unknownTargetCall" : "unknownArgumentCall", { type: call.type, name: call.name }) }));
    }
    if (problems.length) return [];
    return formulaEmptyValueCalls(draft, read.props).map(({ start, end }) => ({ start, end: formulaEmptyCallEnd(draft, pieces, end), warning: true,
      kind: "emptyValue", line: t("emptyValueCall") }));
  }, [debug, preview, problems.length, draft, read, pieces, knownNames, t]);
  const marks = useMemo(() => [...problems.map((item) => formulaUnderlined(pieces, item)), ...emptyCalls], [problems, emptyCalls, pieces]);
  // After a page name's "." a property may follow too.
  const afterPage = problem?.key === "method" && names.some((name) => name.page
    && new RegExp(`(?:^|[^A-Za-z0-9_])${name.name}\\s*\\.\\s*$`, "u").test(draft));
  // Their words keep a particle pair as written ("Nope은(는)"). Its place
  // follows in a deeper red.
  const errors = problems.slice(0, FORMULA_SHOWN_LINES).map((item) => ({
    words: t(`errors.${afterPage && item === problem ? "pageMethod" : item.key}`, {
      token: item.token, name: item.name, left: item.left, right: item.right, type: item.type,
      expected: item.expected, given: item.given, ...item.values, postProcess: [],
    }),
    place: formulaProblemPlace(item.raw ? item : { ...item, start: shown(item.start), end: shown(item.end) }),
  }));
  const error = errors.length > 0;
  const errorLines = error ? <span className={styles.error} role="alert">{errors.map((line, index) => <span key={index}>
    <span>{line.words}</span>{line.place ? <span className={styles.errorPlace}>{line.place}</span> : null}
  </span>)}</span> : null;
  // With no page to run it on it is checked alone: valid, of its type, a list's by its items'.
  const validLine = (type: string) => <><span className={styles.resultValue}><span className={styles.valid}>{t("valid")}</span></span>
    <span className={styles.typeBadge} data-formula-type>{t("typeLabel", { type })}</span></>;
  const alone = !row && !unpreviewed ? formulaStaticResult(draft, read.props, names, read.propsByDb) : null;
  const aloneName = !alone ? "" : alone.type === "list" && alone.items && !["unknown", "undefined"].includes(alone.items)
    ? t(`listTypes.${alone.items}`) : t(`types.${alone.type}`);
  // A result with nothing in it is named by the formula's own type.
  const empty = preview ? formulaResultEmpty(preview.value) : false;
  // Whatever it gives, it is named by its own type.
  // Its own name is of the type it has as saved.
  const shape = formulaStaticResult(draft, read.props, names, read.propsByDb);
  const resultType = preview ? (shape ? shape.type : formulaResultType(preview.value)) : waits ? shape?.type ?? null : null;
  const shapeItems = shape?.items && !["unknown", "undefined"].includes(shape.items) ? shape.items : shape ? formulaLoneListItems(draft, props) : undefined;
  const itemType = shape ? shapeItems ?? null : preview ? formulaListItemType(preview.value) : null;
  const typeName = resultType === "list" && itemType ? t(`listTypes.${itemType}`) : resultType ? t(`types.${resultType}`) : null;

  const choices = useMemo(() => pageless ? [] : formulaPropertyChoices(props, prop), [pageless, props, prop]);
  const groups = useMemo(() => formulaSuggestions(draft, cursor, choices, names, reads.propsByDb), [draft, cursor, choices, names, reads.propsByDb]);
  const enclosing = useMemo(() => groups.length ? "" : formulaEnclosingCall(draft, cursor), [groups, draft, cursor]);

  // A modal layer over the cell it opened from: Escape closes its picker,
  // then it, once nothing opened over it takes the key.
  const escapeRef = useRef<() => void>(() => undefined);
  const { zIndex, onKeyDown: layerKeys } = useOverlayLayer(!sheet, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], restoreFocus: true, onEscape: () => escapeRef.current(),
  });

  // The editor takes focus once, when it opens, what is typed meanwhile going in (focusOpenedField).
  const formulaField = () => dialogRef.current?.querySelector<HTMLElement>("[data-formula-input]");
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => focusOpenedField(formulaField, { place: () => inputRef.current?.focus(saved.length) }), []);

  function close() {
    if (draft !== kept || (fresh && draft.trim())) onSave(draft, formulaSavedResult(shape));
    else if (rowId !== undefined || fromRow) noteUnchangedStep(prop.databaseId, prop.id);
    onClose();
  }
  escapeRef.current = close;

  function keep() {
    onSave(draft, formulaSavedResult(shape));
    if (!keepOpen) {
      onClose();
      return;
    }
    keepDraft();
    focusOpenedField(formulaField, { place: () => inputRef.current?.focus(cursor) });
  }

  // Closing the row list puts focus back on its button, inside the editor.
  function closePicker() {
    setPickerOpen(false);
    setSearch("");
  }

  function edit(text: string, at: number) {
    setDraft(text);
    setCursor(at);
    focusOpenedField(formulaField, { place: () => inputRef.current?.focus(at) });
  }

  // A suggestion or a tab is written as typing is, so Undo takes a
  // suggestion back with the name typed for it; "모든 변경 취소" and other
  // whole changes stay Undo steps of their own.
  function type(text: string, at: number, completing = false) {
    inputRef.current?.replace(text, at, completing);
    edit(text, at);
  }

  // An entry goes in at the caret, the caret after it; on a phone with the field left, at the formula's start (its list
  // started over), the field taking the caret back at the formula's end.
  function insert(item: FormulaHelperItem) {
    const next = formulaInsert(draft, cursor, formulaHelperItemText(item)), away = phone && !caretRef.current?.contains(document.activeElement);
    type(next.text, away ? next.text.length : next.cursor, Boolean(formulaWordAt(draft, cursor).word));
  }

  // Its keys (formulaEditorKeys.ts). The editor marks Escape handled itself (ProseMirror does), so the layer never
  // hears it; here it closes the editor as Escape does elsewhere, and ⌘Enter as Escape does.
  function onEditorKeyDown(event: KeyboardEvent) {
    const key = formulaEditorKey(event, { menuOpen: pickerOpen, suggesting: helperOpen && groups.length > 0, typing: Boolean(formulaWordAt(draft, cursor).word) });
    if (key === "close") { event.preventDefault(); close(); }
    else if (key === "tab") { event.preventDefault(); type(draft.slice(0, cursor) + "\t" + draft.slice(cursor), cursor + 1); }
    else if (key === "list") helperKeys.current?.(event);
  }

  // The rows to preview on, found while the picker is open alone and once for each search, its list drawn around what it shows (usePickerWindow).
  // A phone's is a sheet of its own (FormulaPreviewRowSheet).
  const popover = pickerOpen && !phone;
  const shownRows = useMemo(() => !popover || !rows ? [] : !search.trim() ? [...rows]
    : rows.filter(candidate => (candidate.title || "").toLowerCase().includes(search.trim().toLowerCase())), [popover, rows, search]);
  const previewPicker = useNativeAutocomplete({ items: shownRows, query: search, onQuery: setSearch,
    inputRef: previewInput, listRef: previewList, popoverRef: previewMenu, label: t("previewSearch"), open: popover,
    commitTab: false, keyOf: candidate => candidate.id, textOf: candidate => plainTitleOf(candidate) || untitledPageDisplayTitle(candidate),
    onPick: candidate => { setPreviewRowId(candidate.id); closePicker(); } });
  const previewLines = usePickerWindow({ scrollRef: previewMenu, open: popover, count: shownRows.length, lines: shownRows, keyAt: (index) => shownRows[index].id,
    sizeAt: () => 28, gap: 1, focused: previewPicker.active });
  const previewOption = (candidate: Page) => (
    <NativePickerOption key={candidate.id} state={previewPicker.state} itemKey={candidate.id}
      aria-selected={candidate.id === row?.id} className={styles.pickerItem}>
      {({ labelProps }) => <>
      <span className={styles.pickerIcon} aria-hidden="true"><FileText size="tiny" /></span>
      <span {...labelProps} className={styles.pickerName}>{plainTitleOf(candidate) || untitledPageDisplayTitle(candidate)}</span>
      {candidate.id === row?.id ? <span className={styles.pickerCheck} aria-hidden="true"><CheckIcon size="small" /></span> : null}
      </>}
    </NativePickerOption>
  );
  useOverlayLayer(popover, { kind: "picker", ref: previewMenu, inside: () => [pickerRef.current],
    onEscape: closePicker, onOutsidePress: closePicker });
  // From the foot of the cell it opens from, as the date's window.
  // An automation's hangs from its value the same way: under it, or over a value window from its "Σ … ›" line, moved
  // into the window 12px from its edges.
  // From a property's "수식 편집" row it hangs under the row, its end on the row's end, moved up into the window 12px from
  // its foot where it is taller than the room under the row.
  // A phone's sheet takes the whole screen, hung from nothing.
  // A wider touch screen's window stands in the screen's middle, hung from nothing too.
  const hung = anchor && !sheet && !touchWindow ? anchor : null;
  const anchoredPlace = usePopoverPlacement(dialogRef, hung ? (size, viewport) => placeAround(hung, size, viewport,
    fromRow ? ROW_PLACEMENT : above ? { ...FOOT_PLACEMENT, prefer: "above" } : FOOT_PLACEMENT) : null, [hung, above, fromRow], undefined, false);

  // The editor opens from inside a cell; its clicks and keys stay its own.
  const contain = { onClick: stop, onMouseDown: stop, onPointerDown: stop, onKeyDown: stop };
  const section = (
      <section
        ref={dialogRef}
        className={sheet ? phoneStyles.editor : touchWindow ? `${phoneStyles.editor} ${touchStyles.window}` : styles.dialog}
        style={sheet || touchWindow ? undefined : hung ? popoverPlacementStyle(anchoredPlace) : { top: 72 }}
        data-anchored={hung ? true : undefined}
        data-formula-touch-window={touchWindow ? "" : undefined}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        data-formula-editor
        onKeyDown={(event) => {
          // Its keys stay its own (the cell under it hears none), so it hears Escape here.
          layerKeys(event);
        }}
      >
        <header className={styles.header}>
          <h2 id={titleId}>{t("title")}</h2>
          {/* A phone's "?" after the title opens the guide's formulas; a computer's shows or hides the suggestions. */}
          {phone ? <GuideHelpButton place="formulas" className={styles.iconButton} /> : <button type="button" className={styles.iconButton}
            aria-label={t("helperToggle")} aria-pressed={helperOpen} onClick={() => setHelperOpen((open) => !open)}><QuestionCircleIcon size="small" aria-hidden="true" /></button>}
          <span className={styles.headerSpacer} />
          {draft !== kept ? (
            <button type="button" className={styles.discardButton} data-formula-discard
              onClick={() => edit(kept, kept.length)}>{t("discard")}</button>
          ) : null}
          {unpreviewed ? (
            <button type="button" className={styles.keepButton} data-formula-keep={draft !== kept ? "save" : "done"}
              onClick={draft !== kept ? keep : close}>{t(draft !== kept ? "common:actions.save" : "common:actions.done")}</button>
          ) : (
            <button type="button" className={styles.closeButton} aria-label={t("common:actions.close")} data-formula-close onClick={close}>
              <RoundCloseIcon size="tiny" aria-hidden="true" />
            </button>
          )}
        </header>
        {/* On a phone the field left (for the preview's sheet, the debug switch) forgets its caret: the list starts over from the properties, an entry tapped going at the formula's start — redrawn after the press's own reaction. */}
        <div className={codeStyles.editorWrap} onBlur={(event) => { if (phone && !event.currentTarget.contains(event.relatedTarget as Node | null)) startTransition(() => setCursor(0)); }}>
          <FormulaInput
            ref={inputRef}
            caretRef={caretRef}
            value={draft}
            piecesOf={piecesOf}
            label={t("title")}
            placeholder={t("placeholder")}
            invalid={error}
            problems={marks}
            onChange={(text, at) => {
              setDraft(text);
              setCursor(at);
            }}
            onCursor={setCursor}
            onKeyDown={onEditorKeyDown}
          />
        </div>
        {unpreviewed ? (
          <div className={styles.preview} data-formula-syntax-check>
            <div className={styles.previewRow}><span>{t("syntaxCheck")}</span></div>
            <div className={styles.previewResults} aria-live="polite"><div className={styles.previewResult}>
              {errorLines ?? validLine(t(`types.${formulaStaticResultType(draft, props, names)}`))}
            </div></div>
          </div>
        ) : <div className={styles.preview}>
          <div className={styles.previewRow} data-formula-preview-row>
            <span className={styles.previewLabel}>{t("preview")}</span>
            {/* With no rows it reads "페이지 선택" and finds none. */}
            <span className={styles.pickerWrap} data-formula-preview-rows={row ? undefined : "none"}>
              <button ref={pickerRef} type="button" className={styles.picker} data-formula-preview-picker aria-haspopup="listbox" aria-expanded={pickerOpen}
                onClick={() => (pickerOpen ? closePicker() : setPickerOpen(true))}>
                {row ? <span className={styles.pickerIcon} aria-hidden="true"><FileText size="tiny" /></span> : null}
                <span>{row ? plainTitleOf(row) || untitledPageDisplayTitle(row) : t("pickPreview")}</span>
                <ChevronDown size="tiny" aria-hidden="true" className={styles.pickerChevron} />
              </button>
              {pickerOpen && phone ? <FormulaPreviewRowSheet rows={rows} chosen={row?.id} onClose={closePicker}
                onPick={(id) => { setPreviewRowId(id); closePicker(); }} /> : popover ? (
                <div ref={previewMenu} className={styles.pickerMenu}>
                  <input {...previewPicker.inputProps} ref={previewInput} className={styles.pickerSearch} placeholder={t("previewSearch")} autoFocus={fieldFocusOnOpen()} />
                  <div {...previewPicker.listBoxProps} ref={previewList} className={styles.pickerList}>
                    {!rows ? null : !shownRows.length ? <span className={`${styles.pickerItem} ${styles.muted}`}>{t("noResult")}</span> : previewLines.windowed ? (
                      <div ref={previewLines.linesRef} role="presentation" style={pickerWindowBox(previewLines.height)}>
                        {previewLines.lines.map((line) => <div key={line.key} {...pickerWindowLine(line, previewLines.measure)}>
                          {previewOption(shownRows[line.index])}</div>)}
                      </div>
                    ) : shownRows.map(previewOption)}
                  </div>
                </div>
              ) : null}
            </span>
            <button type="button" role="switch" aria-checked={debug} className={styles.debugSwitch} data-formula-debug
              onClick={() => { setDebug(!debug); storeDeviceValue(DEBUG_MODE_KEY, debug ? null : "true"); }}>
              <SwitchMark on={debug} touch={sheet || touchWindow} />
              <span>{t("debugMode")}</span>
            </button>
          </div>
          <div className={styles.previewResults} aria-live="polite">
          <div className={styles.previewResult}>
            {errorLines ?? (!row ? validLine(aloneName) : preview && empty ? (
              // Debug mode or not.
              <>
                <span className={styles.resultValue}><span className={styles.muted}>{t("noOutput")}</span></span>
                {typeName ? <span className={styles.typeBadge} data-formula-type>{t("typeLabel", { type: typeName })}</span> : null}
              </>
            ) : preview ? (
              <>
                <span className={styles.resultValue} data-one-line={debug ? undefined : ""} data-debug={debug ? "" : undefined}>
                  {debug ? (
                    <FormulaDebugValue value={preview.value} checkboxLabel={t("types.checkbox")}
                      text={(item) => formulaItemText(item, bounds, untitledPageDisplayTitle("page"))} />
                  ) : preview.display.checked !== undefined
                    ? <input type="checkbox" checked={preview.display.checked} disabled aria-label={t(`types.checkbox`)} />
                    : preview.display.spans ? <RichTextCellText spans={preview.display.spans} interactive={false} />
                      : preview.display.text || <span className={styles.muted}>{t("noResult")}</span>}
                </span>
                {typeName ? <span className={styles.typeBadge} data-formula-type>{t("typeLabel", { type: typeName })}</span> : null}
              </>
            ) : waits ? <>
              <span className={styles.resultValue}><ComputedWaitMark /></span>
              {typeName ? <span className={styles.typeBadge} data-formula-type>{t("typeLabel", { type: typeName })}</span> : null}
            </> : !draft.trim() ? (
              // An empty formula gives nothing, of a type not known.
              <>
                <span className={styles.resultValue}><span className={styles.muted}>{t("noOutput")}</span></span>
                <span className={styles.typeBadge} data-formula-type>{t("typeLabel", { type: t("types.unknown") })}</span>
              </>
            ) : null)}
          </div>
          {emptyCalls.slice(0, FORMULA_SHOWN_LINES).map((call, index) => (
            <div key={index} className={styles.emptyCall} data-formula-warning={call.kind}>
              <span>{call.line}</span>
              <span className={styles.emptyCallPlace}>{formulaProblemPlace({ key: "emptyValueCall", start: shown(call.start), end: shown(call.end) })}</span>
            </div>
          ))}
          </div>
        </div>}
        {helperOpen ? (
          <FormulaEditorHelper groups={groups} names={names} edit={`${cursor}:${draft}`} enclosing={enclosing} ownerRef={caretRef}
            phone={sheet ? (grouped ? "grouped" : "flat") : touchWindow ? "window" : undefined} unlit={phone} onCaretReady={setHelperKeys} onInsert={insert} />
        ) : null}
      </section>
  );
  if (sheet) return (
    <PhoneSheet title={t("title")} head={false} plain size={grouped ? "full" : "screen"} onClose={close}
      data={{ "data-formula-sheet": grouped ? "grouped" : "flat" }}>
      <div className={phoneStyles.contain} {...contain}>{section}</div>
    </PhoneSheet>
  );
  const dialog = (
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} {...contain}>
      <Backdrop className={touchWindow ? touchStyles.shade : styles.backdrop} onClick={close} />
      {section}
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}

function stop(event: { stopPropagation: () => void }) {
  event.stopPropagation();
}
