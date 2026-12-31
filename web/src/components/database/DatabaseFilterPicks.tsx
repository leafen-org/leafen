import { useMemo, useRef, useState } from "react";
import { CheckIcon, XMarkIcon } from "@/icons/leafen";
import { SearchClearButton } from "@/components/PageActionSearch";
import { pickerWindowBox, pickerWindowLine, type PickerWindowLine } from "@/lib/usePickerWindow";
import { chosenFilterPicks, filterPickLabel, filterPickValue, useChosenPicks, type FilterPick } from "./filterPickLists";
import type { FilterPageMaker } from "./filterPageMaker";
import { isMakingPick, useFilterPageMaking } from "./filterPageMaking";
import { FilterPicksUnfound } from "./FilterPicksUnfound";
import { databaseViewLabels } from "./databaseViewLabels";
import { relationPagesFound } from "./relationPageOrder";
import { useFilterPickWindow } from "./useFilterPickWindow";
import styles from "./DatabaseQuickFilterBar.module.css";
import { useFilterListWalk } from "./useFilterListWalk";
import listStyles from "./filterChoiceList.module.css";
import noteStyles from "./DatabaseFilterPicks.module.css";

/** A pick's mark after its name, in the list and its chip alike: a template's own page's "이 템플릿", as a row named alike isn't. */
export const pickNote = (pick: FilterPick) => pick.note ? <small className={noteStyles.note}>{pick.note}</small> : null;

/**
 * People or pages to choose as many of as wanted, as a filter pill's editor:
 * a field holding the chosen ones as chips with "×", finding the others, the
 * focus left in it after "×", and "ⓧ" once one is chosen or a word typed,
 * emptying both and closing the list where it closes (`onCleared`); then the list — its
 * relative choices first, without icons — the chosen ones marked "✓" at
 * their end, only those around what the window shows drawn once they are many
 * (useFilterPickWindow). Words nobody has leave "결과 없음" where the list was,
 * as a related database with no page yet does before any (`empty`);
 * words no page has, the row making one in the related database where it can
 * be made (`maker`), pressed alone (FilterPicksUnfound).
 */
export function FilterPicks({ label, placeholder, leads, picks, others, empty, value, pages, maker, onChange, onCleared }: {
  label: string;
  placeholder: string;
  leads: readonly FilterPick[];
  picks: readonly FilterPick[];
  /** Chosen pages the list doesn't offer (useFilterPages). */
  others?: readonly FilterPick[];
  /** There is none to offer (useFilterPages). */
  empty?: boolean;
  /** Pages, found where words start (relationPagesFound); people anywhere in a name. */
  pages?: boolean;
  /** Where pages are made when a search finds none (useFilterPageMaker). */
  maker?: FilterPageMaker | null;
  value: unknown;
  onChange(value: unknown[] | undefined): void;
  /** After "ⓧ" emptied it: a pill's editor, a conditional color's list, closes. */
  onCleared?(): void;
}) {
  const labels = databaseViewLabels();
  const [query, setQuery] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const chosen = chosenFilterPicks(value);
  const pagesMade = useFilterPageMaking({ maker, chosen, onChange: (ids) => onChange(ids.map(filterPickValue)) });
  const { made, unlisted } = pagesMade;
  const all = useMemo(() => leads.length ? [...leads, ...picks] : picks, [leads, picks]);
  // One made here is named by its words where the list doesn't name it yet.
  const named = [...useChosenPicks(useMemo(() => made.length ? [...made, ...all] : all, [all, made]), chosen, others), ...pagesMade.making];
  const toggle = (id: string) => {
    pagesMade.relist();
    const next = chosen.includes(id) ? chosen.filter((item) => item !== id) : [...chosen, id];
    onChange(next.length ? next.map(filterPickValue) : undefined);
  };
  // One chosen in the list, the letters that found it go, and the list is whole again for the next.
  const choose = (id: string) => { toggle(id); setQuery(""); };
  const shown = useMemo(() => {
    const words = query.trim().toLocaleLowerCase(), listed = unlisted.size ? all.filter((pick) => !unlisted.has(pick.id)) : all;
    return pages ? relationPagesFound(listed, query, filterPickLabel) : words ? listed.filter((pick) => pick.label.toLocaleLowerCase().includes(words)) : listed;
  }, [all, pages, query, unlisted]);
  // The words go and the field lets go of the keys, the chip showing at once.
  const makePage = (words: string) => {
    setQuery("");
    walk.restart();
    inputRef.current?.blur();
    pagesMade.make(words);
  };
  // The first lit, the arrows moving it and Enter choosing it, as the options' list.
  const listRef = useRef<HTMLDivElement>(null);
  const walk = useFilterListWalk({ listRef, count: shown.length, content: shown, onChoose: (index) => choose(shown[index]!.id) });
  const { litIndex } = walk;
  const { drawn } = useFilterPickWindow(shown, { size: 28, gap: 1, lit: litIndex, listRef });
  const row = (line: PickerWindowLine) => {
    const { index } = line, pick = shown[index]!, picked = chosen.includes(pick.id), icon = pick.icon?.("row");
    const option = (
      <button key={pick.id} id={`filter-pick-${pick.id}`} type="button" role="option" aria-selected={picked} className={styles.editorOption}
        aria-setsize={drawn.windowed ? shown.length : undefined} aria-posinset={drawn.windowed ? index + 1 : undefined}
        data-filter-pick={pick.id} data-page={pick.page && icon ? "" : undefined} {...walk.line(index)} onClick={() => choose(pick.id)}>
        {icon ? <span className={styles.editorPickIcon} aria-hidden="true">{icon}</span> : null}
        <span className={styles.editorPickLabel}>{pick.label}{pickNote(pick)}</span>
        {picked ? <CheckIcon size="small" className={styles.editorPickCheck} aria-hidden="true" /> : null}
      </button>
    );
    return line.top === undefined ? option : <div key={pick.id} {...pickerWindowLine(line, drawn.measure)}>{option}</div>;
  };
  return (
    <div className={`${styles.editorOptions} ${listStyles.choices}`} data-filter-picks="">
      <div className={styles.editorOptionSearch} {...walk.field}>
        {/* The chips and what's typed wrap in their own place, "ⓧ" keeping the first line's end, as the options' field. */}
        <div className={`${styles.editorOptionPicks} ${listStyles.picks}`}>
          {named.map((pick) => {
            const icon = pick.icon?.("chip");
            return (
              <span key={pick.id} className={styles.editorPick} data-with-icon={icon ? "" : undefined} data-page={pick.page ? "" : undefined}>
                {icon ? <span className={styles.editorPickIcon} aria-hidden="true">{icon}</span> : null}
                <span className={pick.page ? noteStyles.chosenPage : undefined}>{pick.label}{pickNote(pick)}</span>
                <button type="button" className={noteStyles.remove} aria-label={labels.sheetRemoveChoice(pick.label)} disabled={isMakingPick(pick.id)}
                  onClick={() => { toggle(pick.id); inputRef.current?.focus(); }}>
                  <XMarkIcon size="small" aria-hidden="true" />
                </button>
              </span>
            );
          })}
          <input ref={inputRef} value={query} placeholder={named.length ? "" : placeholder} aria-label={label}
            aria-activedescendant={shown[litIndex] ? `filter-pick-${shown[litIndex]!.id}` : undefined}
            onChange={(event) => { setQuery(event.target.value); walk.restart(); }} onKeyDown={walk.onKeyDown} />
        </div>
        <SearchClearButton value={named.length > 0 || query !== ""} small className={styles.editorClearAll} label={labels.sheetClearValue}
          inputRef={onCleared ? undefined : inputRef} onClear={() => {
            if (chosen.length) onChange(undefined);
            setQuery("");
            walk.restart();
            onCleared?.();
          }} />
      </div>
      {shown.length === 0 && (empty || query.trim())
        ? <FilterPicksUnfound words={query.trim()} database={pages && query.trim() ? maker?.database : undefined} onMake={() => makePage(query.trim())} />
        : <div ref={listRef} role="listbox" aria-multiselectable="true" aria-label={label} className={`${styles.editorOptionList} ${listStyles.list}`} data-edge-fade="">
          {drawn.windowed
            ? <div ref={drawn.linesRef} role="presentation" style={pickerWindowBox(drawn.height)}>{drawn.lines.map(row)}</div>
            : drawn.lines.map(row)}
        </div>}
    </div>
  );
}
