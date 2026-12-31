import { useMemo, useRef, useState } from "react";
import { CheckIcon, XMarkBoldSmallIcon, XMarkIcon } from "@/icons/leafen";
import { pageHref } from "@/lib/navigation";
import { mergeStyleModules } from "@/lib/styleModules";
import { pickerWindowBox, pickerWindowLine, type PickerWindowLine } from "@/lib/usePickerWindow";
import { SearchClearButton } from "@/components/PageActionSearch";
import { PhoneSheetGroup, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import { PhoneSheetNoResults } from "../shell/PhoneSheetNoResults";
import { useInSheetWindow } from "../shell/sheetWindow";
import noteStyles from "./DatabaseFilterPicks.module.css";
import { databaseViewLabels } from "./databaseViewLabels";
import { chosenFilterPicks, filterPickLabel, filterPickValue, useChosenPicks, type FilterPick } from "./filterPickLists";
import type { FilterPageMaker } from "./filterPageMaker";
import { isMakingPick, useFilterPageMaking } from "./filterPageMaking";
import { PhoneFilterCreatePage } from "./PhoneFilterCreatePage";
import { relationPagesFound } from "./relationPageOrder";
import { useFilterPickWindow } from "./useFilterPickWindow";
import styles from "./DatabasePhoneFilterValues.module.css";
import windowStyles from "./DatabasePhoneChoiceWindow.module.css";

// People or pages in a wider touch screen's middle window take that window's look too (DatabasePhoneChoiceWindow.module.css).
const inWindowStyles = mergeStyleModules(styles, windowStyles);

function chosenValue(ids: readonly string[]): unknown {
  return ids.length ? ids.map(filterPickValue) : undefined;
}

const choiceNote = (choice: FilterPick) => choice.note ? <small className={noteStyles.note}>{choice.note}</small> : null;

const NONE: readonly FilterPick[] = [];

/**
 * People or pages to choose as many of as wanted: a field holding the chosen
 * ones as chips with "×", finding the others; then the list, the chosen ones
 * marked "✓". Its "ⓧ" shows once one is chosen or a word typed, and its
 * press is `onClear`, emptying the value and closing the sheet, as the
 * options' field (PhoneFilterOptions). A page's chip is a link to it, and a
 * search finding no page offers to make one there (PhoneFilterCreatePage):
 * pressed, its chip shows at once, the words go and the keyboard folds, and
 * the page is made past that frame and chosen.
 *
 * In a wider touch screen's middle window, a quick filter's and a rule's
 * screen alike, the field is on white across the window and the list is the
 * computer's, its first row lit as it opens and the light following the
 * finger or pointer (DatabasePhoneChoiceWindow.module.css). Only the rows
 * around what the sheet shows are drawn once they are many (useFilterPickWindow).
 */
export function PhoneChoiceList({ label, placeholder, leads = NONE, choices, others, empty, value, pages, maker, onChange, onClear, clearStays, condition }: {
  label: string;
  placeholder: string;
  /** "ⓧ" empties the words too and the field takes the keys, the list staying (an automation condition's pages). */
  clearStays?: boolean;
  /** An automation condition's pages on its screen: smaller chips and wider row icons there. */
  condition?: boolean;
  /** Pages, named 17px; people 16px. */
  pages?: boolean;
  /** Where pages are made when a search finds none (useFilterPageMaker); none, "결과 없음". */
  maker?: FilterPageMaker | null;
  /** Choices before the rest: people's "나", a sprint relation's places and a relation's "이 페이지" (useFilterPages); bare where without an icon. */
  leads?: readonly FilterPick[];
  choices: readonly FilterPick[];
  /** Chosen pages the list doesn't offer (useFilterPages). */
  others?: readonly FilterPick[];
  /** There is none to offer (useFilterPages): "결과 없음" before any words. */
  empty?: boolean;
  value: unknown;
  onChange(value: unknown): void;
  onClear(): void;
}) {
  const labels = databaseViewLabels();
  const inWindow = useInSheetWindow();
  const s = inWindow ? inWindowStyles : styles;
  const [query, setQuery] = useState("");
  // The row the window's list lights, by its place: the first as it opens and as the words change.
  const [lit, setLit] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const chosen = chosenFilterPicks(value);
  const pagesMade = useFilterPageMaking({ maker, chosen, onChange: (ids) => onChange(chosenValue(ids)) });
  const { made, unlisted } = pagesMade;
  // One made here is named by its words where the list doesn't name it yet.
  const known = useMemo(() => [...made, ...leads, ...choices], [choices, leads, made]);
  const named = [...useChosenPicks(known, chosen, others), ...pagesMade.making];
  const toggle = (id: string) => {
    pagesMade.relist();
    onChange(chosenValue(chosen.includes(id) ? chosen.filter((item) => item !== id) : [...chosen, id]));
  };
  const createPage = (words: string) => {
    setQuery("");
    inputRef.current?.blur();
    pagesMade.make(words);
  };
  // Words nobody has leave "결과 없음" where the people were, as the options' field; words no page has, the row making one, only that.
  const { shown, leading } = useMemo(() => {
    const words = query.trim().toLocaleLowerCase(), holds = (choice: FilterPick) => !words || choice.label.toLocaleLowerCase().includes(words);
    const shownLeads = leads.filter(holds), listed = unlisted.size ? choices.filter((choice) => !unlisted.has(choice.id)) : choices;
    // Pages are found, where words start (relationPagesFound); people anywhere in a name.
    const found = pages ? relationPagesFound(listed, query, filterPickLabel) : words ? listed.filter(holds) : listed;
    return { shown: shownLeads.length ? [...shownLeads, ...found] : found, leading: shownLeads.length };
  }, [choices, leads, pages, query, unlisted]);
  const litIndex = inWindow ? Math.min(lit, shown.length - 1) : -1;
  // A sheet's row 45px with the line under it, the window's 28px a pixel apart.
  const { listRef, drawn } = useFilterPickWindow(shown, inWindow ? { size: 28, gap: 1, lit: litIndex } : { size: 45 });
  const row = (line: PickerWindowLine) => {
    const { index } = line, choice = shown[index]!, picked = chosen.includes(choice.id);
    const icon = choice.icon?.("sheet"), bare = !icon && index < leading;
    const option = (
      <button key={choice.id} type="button" role="option" aria-selected={picked} aria-setsize={drawn.windowed ? shown.length : undefined}
        aria-posinset={drawn.windowed ? index + 1 : undefined}
        className={inWindow ? s.choice : `${sheetStyles.row} ${s.choice}`} data-bare={bare ? "true" : undefined} data-filter-choice={choice.id}
        data-lit={index === litIndex ? "true" : undefined} onPointerMove={inWindow ? () => { if (index !== litIndex) setLit(index); } : undefined}
        onClick={() => toggle(choice.id)}>
        {bare ? null : <span className={s.choiceIcon} aria-hidden="true">{icon}</span>}
        <span className={sheetStyles.rowLabel}>{choice.label}{choiceNote(choice)}</span>
        {picked ? <CheckIcon size="page" className={s.check} aria-hidden="true" /> : null}
      </button>
    );
    if (line.top === undefined) return option;
    return <div key={choice.id} {...pickerWindowLine(line, drawn.measure)} data-window-line-last={index === shown.length - 1 ? "" : undefined}>{option}</div>;
  };
  const field = (
    <div className={s.search} data-pages={pages ? "true" : undefined} data-condition={condition ? "true" : undefined}>
      <div className={s.picks}>
        {named.map((choice) => {
          const parts = <>
            {choice.icon ? <span className={styles.chipIcon} aria-hidden="true">{choice.icon("sheetChip")}</span> : null}
            <span className={styles.chipLabel}>{choice.label}</span>{choiceNote(choice)}
          </>;
          // A lead names a page by where the filter sits, not one to go to.
          const making = isMakingPick(choice.id), lead = leads.some(({ id }) => id === choice.id);
          return (
            <span key={choice.id} className={styles.chip}>
              {pages && !making && !lead && !choice.unseen ? <a className={styles.chipLink} href={pageHref(choice.id)}>{parts}</a> : parts}
              {/* Its "×" takes it out and leaves the focus in the field, the keyboard up, as the options' field does. */}
              <button type="button" aria-label={labels.sheetRemoveChoice(choice.label)} disabled={making}
                onClick={() => { toggle(choice.id); inputRef.current?.focus({ preventScroll: true }); }}>
                {/* A person's chip takes the thin ✕ a chosen option's chip draws. */}
                {pages ? <XMarkBoldSmallIcon size="small" aria-hidden="true" /> : <XMarkIcon size="small" aria-hidden="true" />}
              </button>
            </span>
          );
        })}
        <input ref={inputRef} value={query} placeholder={named.length ? "" : placeholder} aria-label={label}
          onChange={(event) => { setQuery(event.target.value); setLit(0); }} />
      </div>
      <SearchClearButton value={named.length > 0 || query !== ""} small phone label={labels.sheetClearValue}
        inputRef={clearStays ? inputRef : undefined} onClear={clearStays ? () => { setQuery(""); onClear(); } : onClear} />
    </div>
  );
  const none = shown.length === 0 && (empty || query.trim()) ? (pages && maker && query.trim()
    ? <PhoneFilterCreatePage words={query.trim()} database={maker.database} onPress={() => createPage(query.trim())} />
    : <PhoneSheetNoResults>{labels.noSearchResults}</PhoneSheetNoResults>) : null;
  const list = (
    <div ref={listRef} role="listbox" aria-multiselectable="true" aria-label={label} className={s.list} data-pages={pages ? "true" : undefined}
      data-condition={condition ? "true" : undefined}>
      {drawn.windowed
        ? <div ref={drawn.linesRef} role="presentation" style={pickerWindowBox(drawn.height)}>{drawn.lines.map(row)}</div>
        : drawn.lines.map(row)}
    </div>
  );
  // In the window the field and the list stand in no group of the phone's.
  if (inWindow) return <div className={s.choices}>{field}{none ?? list}</div>;
  return (
    <>
      <PhoneSheetGroup>{field}</PhoneSheetGroup>
      {none ?? <PhoneSheetGroup>{list}</PhoneSheetGroup>}
    </>
  );
}
