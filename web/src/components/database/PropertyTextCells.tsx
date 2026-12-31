import { pageIconSource } from "@/lib/pageNames";
import { useContext, useEffect, useRef, useState, useLayoutEffect } from "react";
import { useCellText } from "./cellText";
import type { DbProperty, Page, TextSpan } from "@/lib/types";
import { hasExplicitPageIcon, PageIconGlyph } from "../page/PageIcon";
import type { PropertyCellPresentation, TitleIconMode } from "./propertyCellTypes";
import { cardShowsPageIcon } from "./CardTitleIcon";
import { ArchivedRowMark } from "./DatabaseArchivedRowsMode";
import { useArchivedTeamspaceRows } from "./archivedTeamspaceRows";
import { shortUrlParts, useUrlDisplay } from "./urlDisplay";
import archivedStyles from "./DatabaseArchivedRows.module.css";
import { CellCommentsContext, useCellCommentPending } from "./cellCommentsContext";
import { propertyLink } from "./propertyLinks";
import { RichTextCellEditor } from "./RichTextCellEditor";
import { RichTextCellShown } from "./RichTextCellShown";
import { rowCellSpans } from "./richTextCellModel";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import styles from "./databaseSheet";
import { showFieldEnd } from "@/lib/fieldEnd";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { composedWordsGo } from "@/lib/composedWordsGo";
import { writesCellWords } from "./cellFieldWords";
import { touchScreen } from "@/lib/screenKind";
import type { TitleValue } from "@/lib/titleMerge";
import { ownWords } from "@/lib/textDirection";
import { ValueBoxLine } from "./ValueEditorBox";
import { valueFieldKeyboard } from "./valueFieldKeyboard";


export function PropertyTextCell({
  row,
  prop,
  value,
  autoFocus,
  onInput,
  onMade,
  presentation = "default",
  titleIcon = "own",
}: {
  row: Page;
  prop: DbProperty;
  value: unknown;
  autoFocus?: boolean;
  /** The value as typed; a title's or a text's with its marks and the value it was typed on, another's words that came to its field among it. */
  onInput: (value: string, spans?: TextSpan[], typedOn?: TitleValue) => void;
  /** The value with letters an input method still makes in it, for this device to keep (RichTextCellEditor). */
  onMade?: (value: string, spans?: TextSpan[], typedOn?: TitleValue) => void;
  presentation?: PropertyCellPresentation;
  titleIcon?: TitleIconMode;
}) {
  const t = useCellText();
  const readOnly = useCellReadOnly();
  const archivedWithTeamspace = useArchivedTeamspaceRows(), archived = Boolean(row.archivedAt) || archivedWithTeamspace && presentation === "default";
  const cellComments = useContext(CellCommentsContext);
  const boxLine = useContext(ValueBoxLine);
  const pending = useCellCommentPending(row.id, prop.id);
  const initial = value == null ? "" : String(value);
  const [text, setText] = useState(initial);
  const [editing, setEditing] = useState(!!autoFocus);
  // A table's title or text sleeps until it is edited; a row page's values and a value opened to edit are awake.
  const [awake, setAwake] = useState(Boolean(autoFocus) || presentation !== "default");
  // Its editor marks the words a comment is written on or kept for, one kept from before among them.
  const marked = pending !== null;
  useEffect(() => { if (marked) setAwake(true); }, [marked]);
  const inputRef = useRef<HTMLInputElement>(null);
  const isLink = prop.type === "url" || prop.type === "email" || prop.type === "phone";
  const urlDisplay = useUrlDisplay(prop);
  const isRowDetailText = presentation === "rowDetail" && prop.type === "rich_text";
  const iconSource = pageIconSource(row);
  // A title's or a text's words are its editor's own (RichTextCellEditor),
  // written to the row as they are typed; only a link's or a number's field
  // below shows this cell's copy of them.
  const richText = prop.type === "title" || prop.type === "rich_text";
  // A table names a row with its page's icon; an untitled one shows it only
  // with an icon of its own or content.
  const showsIcon = titleIcon === "page" ? Boolean((richText ? initial : text).trim()) || cardShowsPageIcon(row)
    : titleIcon === "own" && hasExplicitPageIcon(iconSource);
  const dirtyRef = useRef(false);
  const deferredInitialRef = useRef<string | undefined>(undefined);
  const composingRef = useRef(false);
  // Letters still being made in it go with the page as it goes, or with its cell (composedWordsGo.ts).
  const makingRef = useRef<string | null>(null), giveRef = useRef(onInput);
  giveRef.current = onInput;
  const [making] = useState(() => composedWordsGo(() => {
    const words = makingRef.current;
    makingRef.current = null;
    if (words !== null) giveRef.current(words);
  }));
  useEffect(() => () => { making.give(); making.ended(); }, [making]);
  const trailingCompositionValueRef = useRef<string | null>(null);

  // The field's copy follows the value written elsewhere. A title or a text
  // keeps none: copied after each key it drew the cell once more after every
  // key's own drawing, and React, finding a drawing still due after each of
  // some fifty quick keys in a row, took it for a loop and threw the table
  // away.
  useEffect(() => {
    if (richText) return;
    if (dirtyRef.current) {
      deferredInitialRef.current = initial;
      return;
    }
    deferredInitialRef.current = undefined;
    setText(initial);
  }, [initial, richText]);

  function handleInput(next: string) {
    dirtyRef.current = true;
    setText(next);
    makingRef.current = composingRef.current ? next : null;
    if (composingRef.current) { making.made(); onMade?.(next); return; }
    making.ended();
    const trailingCompositionValue = trailingCompositionValueRef.current;
    if (trailingCompositionValue !== null) {
      trailingCompositionValueRef.current = null;
      if (trailingCompositionValue === next) return;
    }
    onInput(next);
  }

  function startComposition() {
    composingRef.current = true;
    trailingCompositionValueRef.current = null;
  }

  function finishComposition(next: string) {
    composingRef.current = false;
    makingRef.current = null;
    making.ended();
    dirtyRef.current = true;
    setText(next);
    onInput(next);
    trailingCompositionValueRef.current = next;
  }

  // Over its cell where it is, the table not scrolled to it (as the number
  // editor), showing its value's end with the caret there (showFieldEnd);
  // closed, the focus is left nowhere, as the number editor leaves it.
  useLayoutEffect(() => {
    if (!editing && !autoFocus) return;
    const openField = () => {
      const input = inputRef.current;
      if (!input || document.activeElement === input) return;
      input.focus({ preventScroll: true });
      showFieldEnd(input);
    };
    openField();
    requestAnimationFrame(openField);
  }, [autoFocus, editing]);

  function finishEditing() {
    making.give();
    making.ended();
    composingRef.current = false;
    dirtyRef.current = false;
    const deferredInitial = deferredInitialRef.current;
    deferredInitialRef.current = undefined;
    if (deferredInitial !== undefined) setText(deferredInitial);
    setEditing(false);
  }

  if (isLink && (!editing || readOnly)) {
    const link = propertyLink(prop.type, initial);
    const edit = () => { if (readOnly) return; setText(initial); setEditing(true); };
    const editLabel = t("propertyCell:edit", { name: prop.name });
    const writtenInCell = (shown: HTMLDivElement | null) => writesCellWords(shown, (typed) => giveRef.current(typed));
    if (!initial.trim()) {
      return (
        <div className={styles.linkCell} ref={readOnly ? undefined : writtenInCell}>
          <button type="button" className={styles.numberDisplay} aria-label={editLabel} {...readOnlyStop(readOnly)} onClick={edit}>
            <span className={styles.cellEmpty}>&nbsp;</span>
          </button>
        </div>
      );
    }
    const short = prop.type === "url" && !urlDisplay.full;
    const words = short ? (() => {
      const { host, path } = shortUrlParts(initial);
      return <>{host}{path ? <span className={styles.urlPath}>{path}</span> : null}</>;
    })() : initial;
    // The value itself is the link, in the text's color over a
    // faint line, and the rest of the box edits it; a URL that holds no link is
    // plain text. On a pinned line or a wiki bar its words are the value's,
    // opening its box, its link one of its tools (ValueBoxLine).
    const linked = link && !(boxLine && !readOnly && !touchScreen());
    return (
      <div className={`${styles.numberDisplay} ${styles.linkCell}`} onClick={edit} ref={readOnly ? undefined : writtenInCell}>
        <span className={styles.linkValue} data-url-short={short ? "" : undefined} title={short && !link ? initial : undefined}
          {...ownWords(presentation === "default" ? "ltrCell" : "ltr")}>
          {link && linked ? (
            <a className={styles.linkText} href={link.href ?? undefined} target={prop.type === "url" ? "_blank" : undefined} rel="noreferrer noopener"
              tabIndex={readOnly ? -1 : undefined}
              title={short ? initial : undefined} onClick={(event) => event.stopPropagation()}>
              {words}
            </a>
          ) : <span>{words}</span>}
        </span>
        <button type="button" className={styles.linkEdit} aria-label={editLabel} {...readOnlyStop(readOnly)}
          onClick={(event) => { event.stopPropagation(); edit(); }} />
      </div>
    );
  }

  // A title or text value keeps its formatting, links and mentions. A table's
  // shows its words until it is edited, its editor made then (RichTextCellShown).
  if (prop.type === "title" || prop.type === "rich_text") {
    const fieldClass = `${styles.cellInput} ${styles.richCellInput} ${isRowDetailText ? styles.rowTextCell : ""}`;
    // Its words read their own way under a right-to-left screen, a table's
    // line cut at the column's end as its others (ownWords).
    const ownWay = ownWords(presentation === "default" ? "cell" : "words");
    // Its marked words open their thread in its woken editor (RichTextCellEditor).
    const onCommentMark = cellComments ? (commentIds: readonly string[], rect: DOMRect) =>
      cellComments.open({ rowId: row.id, property: { id: prop.id, name: prop.name, type: prop.type, config: prop.config }, commentIds, rect }) : undefined;
    const editor = !awake || readOnly ? (
      <RichTextCellShown spans={rowCellSpans(row, prop.id, value)} value={value} shiftBreaks={prop.type === "rich_text"}
        ariaLabel={t("propertyCell:edit", { name: prop.name })} className={fieldClass}
        dataAttributes={prop.type === "title" ? { "data-table-title-input": "", ...ownWay } : ownWay} onWake={() => setAwake(true)} />
    ) : (
      <RichTextCellEditor
        lineRules
        spans={rowCellSpans(row, prop.id, value)}
        value={value}
        multiline={isRowDetailText}
        // A table's text cell takes a line with ⇧Enter; Enter still ends it, a page's text property's too.
        shiftBreaks={prop.type === "rich_text"}
        enterEnds={isRowDetailText}
        pastedLines={isRowDetailText ? undefined : "keep"}
        // A title cell's chosen words take no bar, a text cell's do (RichTextCellEditor's title).
        titleCell={prop.type === "title"} names={prop.type === "title" ? row.id : undefined}
        textCell={prop.type === "rich_text"}
        // A text value takes the phone's strip on the keyboard, a table's and a row page's, a title none (CellPhoneStrip);
        // a row page's takes a wider touch screen's tools under its caret (RichTextCellEditor's touchValue).
        phoneStrip={prop.type === "rich_text"}
        touchValue={isRowDetailText}
        autoFocus={autoFocus}
        // A row page's value, drawn as its page opens, has its editor made after that frame (RichTextCellEditor).
        afterPaint={presentation === "rowDetail" && !autoFocus}
        ariaLabel={t("propertyCell:edit", { name: prop.name })}
        className={fieldClass}
        pageId={row.id} propertyId={prop.id} inviteOn={presentation === "rowDetail" ? row.id : undefined}
        dataAttributes={prop.type === "title" ? { "data-table-title-input": "", ...ownWay }
          : isRowDetailText ? { "data-row-property-text": "true", ...ownWay } : ownWay}
        // Another person's words, or another window's, show in it as they are saved, caret in it or not (richTextCellEngine.ts `follows`).
        follows
        onChange={({ value: typed, spans, typedOn }) => onInput(typed, spans, typedOn && { title: typedOn.value, spans: typedOn.spans })}
        onMade={onMade && (({ value: typed, spans, typedOn }) => onMade(typed, spans, typedOn && { title: typedOn.value, spans: typedOn.spans }))}
        onComment={cellComments?.canComment && prop.type === "rich_text" ?
          (at) => cellComments.start({ rowId: row.id,
            property: { id: prop.id, name: prop.name, type: prop.type, config: prop.config }, ...at }) :
          undefined}
        onCommentMark={onCommentMark}
        commentPending={pending}
      />
    );
    return prop.type === "title" ? (
      <span className={`${styles.titleCell} ${archived ? archivedStyles.title : ""}`} data-archived-row-title={archived ? "" : undefined} data-search-text>
        {showsIcon && (
          <span className={styles.titleCellIcon} aria-hidden="true" data-title-icon={titleIcon}>
            <PageIconGlyph page={iconSource} size={18} fallback={titleIcon === "page" ? "file" : "none"} />
          </span>
        )}
        {editor}
        {archived ? <ArchivedRowMark label={Boolean(row.archivedAt)} /> : null}
      </span>
    ) : editor;
  }

  return (
    <input
      ref={inputRef}
      className={styles.cellInput}
      data-focus-leaves=""
      type="text"
      {...valueFieldKeyboard(prop.type)}
      aria-label={t("propertyCell:edit", { name: prop.name })}
      placeholder=""
      value={text}
      readOnly={readOnly}
      tabIndex={readOnly ? -1 : undefined}
      onChange={(event) => handleInput(event.target.value)}
      onCompositionStart={startComposition}
      onCompositionEnd={(event) => finishComposition(event.currentTarget.value)}
      onBlur={finishEditing}
      onKeyDown={(event) => {
        if (imeComposing(event)) return;
        if (fieldEnter(event) || event.key === "Escape") event.currentTarget.blur();
      }}
    />
  );
}
