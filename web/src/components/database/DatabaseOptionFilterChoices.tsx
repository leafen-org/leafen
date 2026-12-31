import { Fragment, type MouseEvent, useContext, useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ChevronDown, XMarkIcon } from "@/icons/leafen";
import { SearchClearButton } from "@/components/PageActionSearch";
import type { DbProperty } from "@/lib/types";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { chipStyle } from "./colors";
import { MenuSelectCaret } from "./MenuSelect";
import { databaseViewLabels } from "./databaseViewLabels";
import { statusGroupColumns, statusGroupForOption, statusGroupLabelKey, statusOptionsByOption, statusStageOf } from "./propertyStatusPolicy";
import { StatusGroupLabel } from "./StatusGroupLabel";
import { statusFilterFolded } from "./statusRowOptions";
import { PropertyTypeIcon } from "./PropertyTypeIcon";
import selectStyles from "./MenuSelect.module.css";
import styles from "./DatabaseQuickFilterBar.module.css";
import ownStyles from "./DatabaseOptionFilterChoices.module.css";
import windowStyles from "./DatabaseOptionFilterWindow.module.css";
import { FILTER_LIST_WITH_KEYS, useFilterListWalk } from "./useFilterListWalk";
import listStyles from "./filterChoiceList.module.css";
import { mergeStyleModules } from "@/lib/styleModules";
import { ownWords } from "@/lib/textDirection";
import { chosenOptionsNow, goneOptionName } from "@/shared/database/queryGoneOptions";
import { optionsFound } from "./optionSearch";

type Option = { id?: string; name?: string; color?: string };

// In a wider touch screen's middle window its parts take that window's look too (DatabaseOptionFilterWindow.module.css).
const inWindowStyles = mergeStyleModules(styles, windowStyles);

/** The options a select's or status's filter value names, by ID or name. */
export function chosenFilterOptions(value: unknown): Set<string> {
  if (Array.isArray(value)) return new Set(value.filter((item): item is string => typeof item === "string" && item !== ""));
  return typeof value === "string" && value ? new Set([value]) : new Set();
}

/**
 * A select's, multi-select's or status's filter values to tick any of, as
 * a pill's editor and an advanced rule's list show them: a select's
 * options under a search, a status's groups and options.
 *
 * In the window in the middle of a touch screen wider than a phone
 * (`inWindow`, QuickFilterSheet) the same list under a phone's white field of chips and "ⓧ" — whose press takes the filter away
 * (`onCleared`), its value left as it was — in a touch screen's sizes.
 */
export function OptionFilterChoices({ property, value, inWindow = false, onChoose, onCleared }: {
  property: DbProperty;
  value: unknown;
  inWindow?: boolean;
  /** The values chosen, or nothing when cleared. */
  onChoose(next: string[] | undefined): void;
  /** After "ⓧ" emptied it: a pill's editor, a rule's list, closes (SelectFilterChoices). */
  onCleared?(): void;
}) {
  const s = inWindow ? inWindowStyles : styles;
  const chosen = chosenOptionsNow(property.config, chosenFilterOptions(value));
  return property.type === "status"
    ? <StatusFilterChoices property={property} chosen={chosen} s={s} inWindow={inWindow}
      onChoose={(next) => onChoose(next.length ? next : undefined)} />
    : <SelectFilterChoices property={property} chosen={chosen} s={s} inWindow={inWindow} onChoose={onChoose} onCleared={onCleared} />;
}

/**
 * An advanced filter rule's options: a button holding each chosen option as
 * its chip, a line of them showing, and under it, 260 wide from its start,
 * the options' list to tick any of — a rule the API made with several ("a",
 * "c") shows and edits them all.
 */
export function OptionFilterRuleValue({ property, value, onChange }: {
  property: DbProperty;
  value: unknown;
  onChange(next: string[] | undefined): void;
}) {
  const labels = databaseViewLabels();
  const { t } = useTranslation("propertyCell");
  // Its ⌄ its rule's, as the rule's other choices (MenuSelectCaret).
  const placeCaret = useContext(MenuSelectCaret);
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null), panelRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(panelRef, open
    ? (size, viewport) => placeAround(popoverRectOf(buttonRef.current)!, size, viewport, { gap: 0, align: "start", alignFallback: true })
    : null, [open], undefined, { kind: "menu", restoreFocus: false, onEscape: () => { setOpen(false); buttonRef.current?.focus({ preventScroll: true }); },
    onOutsidePress: () => setOpen(false), inside: () => [buttonRef.current] });
  const chips = optionChips(property, chosenOptionsNow(property.config, chosenFilterOptions(value)), t);
  // Its search takes the keys as it opens, or a status's list, which has none: from an advanced rule's "옵션 선택" a
  // letter typed goes into its search.
  useEffect(() => { if (open) panelRef.current?.querySelector<HTMLElement>(`input, ${FILTER_LIST_WITH_KEYS}`)?.focus({ preventScroll: true }); }, [open]);
  return (
    <span className={selectStyles.menuSelect} data-notion-select="">
      <button ref={buttonRef} type="button" className={`${selectStyles.menuSelectButton} ${styles.ruleOptionsButton}`} data-notion-select-button=""
        aria-label={labels.filterValueFor(property.name)} aria-haspopup="listbox" aria-expanded={open} data-filter-rule-options=""
        onClick={() => setOpen(!open)}>
        {chips.length ? (
          <span className={styles.ruleOptionChips}>
            {chips.map((chip) => (
              <span key={chip.key} className={styles.editorChip} style={chipStyle(chip.color)}>
                <span className={styles.editorChipText} {...ownWords()}>{chip.name}</span>
              </span>
            ))}
          </span>
        ) : <span className={selectStyles.menuSelectLabel} data-placeholder="true">{labels.chooseOption}</span>}
        {placeCaret ?? <ChevronDown size="tiny" aria-hidden="true" />}
      </button>
      {open && createPortal(
        <div ref={panelRef} className={`${styles.popover} ${styles.rulePopover}`} data-filter-rule-options-list=""
          style={{ position: "fixed", ...popoverPlacementStyle(place) }}>
          {/* A select's "ⓧ" clearing them all, or what was typed, closes it, the button reading "옵션 선택" again; a
              status's "선택 취소" leaves its list open, unticked. */}
          <OptionFilterChoices property={property} value={value}
            onChoose={(next) => { onChange(next); if (!next && property.type !== "status") setOpen(false); }} onCleared={() => setOpen(false)} />
        </div>, document.body,
      )}
    </span>
  );
}

// The chips a rule's button shows, in the order it names them: an option
// as itself, a status group as its options (a group standing alone by its
// name in the reader's language), and what the property no longer has by the
// name it had.
function optionChips(property: DbProperty, chosen: ReadonlySet<string>, t: (key: string) => string) {
  const options = (Array.isArray(property.config?.options) ? property.config.options : []) as Option[];
  const groups = property.type === "status" ? statusGroupColumns(property.config) : [];
  const listed = property.type === "status" ? statusOptionsByOption(property.config) : [];
  const chips: { key: string; name: string; color?: string }[] = [];
  const add = (key: string, name: string, color?: string) => {
    if (!chips.some((chip) => chip.key === key)) chips.push({ key, name, color });
  };
  for (const value of chosen) {
    const group = groups.find((candidate) => candidate.id === value || candidate.name === value);
    const members = group ? listed.filter((option) => statusGroupForOption(property.config, option)?.id === group.id) : [];
    const option = options.find((candidate) => candidate.id === value || candidate.name === value);
    if (members.length) for (const member of members) add(member.id, member.name, member.color);
    else if (group) {
      const key = statusGroupLabelKey(groups, group);
      add(group.id, key ? t(key) : group.name, group.color);
    } else if (option) add(option.id ?? value, option.name ?? value, option.color);
    // One a status no longer has shows none: its rule goes on, and takes no page.
    else if (property.type !== "status") add(value, goneOptionName(property.config, value) ?? value);
  }
  return chips;
}

function SelectFilterChoices({ property, chosen, s, inWindow, onChoose, onCleared }: {
  property: DbProperty;
  chosen: ReadonlySet<string>;
  /** Its classes, a middle window's with the desktop's (inWindowStyles). */
  s: Readonly<Record<string, string>>;
  inWindow: boolean;
  onChoose(next: string[] | undefined): void;
  onCleared?(): void;
}) {
  const labels = databaseViewLabels();
  const [query, setQuery] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  // "ⓧ" shows once an option is chosen or a word typed, and empties both and closes what it is in — a pill's
  // editor, the focus going back to what opened it (the pill, or the filter button that made it), a rule's list.
  const clearable = chosen.size > 0 || query !== "";
  const options = (Array.isArray(property.config?.options) ? property.config.options : []) as Option[];
  const matching = optionsFound(options, query);
  // A verification's three states tick plainly, with nothing to search.
  const statesOnly = (property.config as { filtersByStateOnly?: boolean } | undefined)?.filtersByStateOnly === true;
  const optionId = (option: Option) => option.id ?? option.name ?? "";
  const isOn = (option: Option) => chosen.has(optionId(option)) || (option.name ? chosen.has(option.name) : false);
  const toggle = (option: Option) => {
    const id = optionId(option), on = isOn(option), next = new Set(chosen);
    if (on) { next.delete(id); if (option.name) next.delete(option.name); } else next.add(id);
    onChoose([...next]);
  };
  // One chosen in the list, the letters that found it go, and the list is whole again for the next.
  const choose = (option: Option) => { toggle(option); setQuery(""); };
  // The option the list lights: its first as it opens and as the search changes, moved by ↑↓, chosen by Enter.
  const listRef = useRef<HTMLDivElement>(null);
  const walk = useFilterListWalk({ listRef, count: matching.length, content: `${query}\n${options.length}`, onChoose: (index) => choose(matching[index]!) });
  const { litIndex } = walk;
  // Under its search the list scrolls alone; a middle window scrolls whole.
  const apart = !statesOnly && !inWindow;
  return (
    <div className={`${s.editorOptions} ${apart ? listStyles.choices : ""}`}>
      {statesOnly ? null : <div className={s.editorOptionSearch} {...walk.field}>
        {/* A chosen option as a chip with its "×", and "ⓧ" clearing them all:
            the chips and what's typed wrap in their own place, the "ⓧ" keeping the first line's end. */}
        <div className={s.editorOptionPicks}>
        {[...chosen].map((id) => {
          const option = options.find((candidate) => candidate.id === id || candidate.name === id);
          return option ? <span key={id} className={`${s.editorChip} ${s.editorChipRemovable}`} style={chipStyle(option.color)}>
            <span className={s.editorChipText} {...ownWords()}>{option.name}</span>
            <button type="button" tabIndex={-1} aria-label={labels.removeQuickFilter(option.name ?? "")} onClick={() => toggle(option)}>
              <XMarkIcon size="small" aria-hidden="true" />
            </button>
          </span> : null;
        })}
        <input ref={searchRef} value={query} placeholder={chosen.size ? "" : labels.filterOptionsPlaceholder}
          aria-label={labels.filterValueFor(property.name)} aria-activedescendant={matching.length ? `filter-option-${optionId(matching[litIndex]!)}` : undefined}
          onChange={(event) => { setQuery(event.target.value); walk.restart(); }} onKeyDown={walk.onKeyDown} />
        </div>
        {/* A 16px chips-field "ⓧ" (a select pill's and the trash filters' alike). */}
        <SearchClearButton value={clearable} small phone={inWindow} className={s.editorClearAll} tabIndex={-1} label={labels.sheetClearValue}
          inputRef={onCleared ? undefined : searchRef} onClear={() => {
            if (chosen.size && !inWindow) onChoose(undefined);
            setQuery("");
            walk.restart();
            onCleared?.();
          }} />
      </div>}
      <div ref={listRef} role="listbox" aria-multiselectable="true" aria-label={labels.filterValueFor(property.name)}
        className={`${s.editorOptionList} ${apart ? listStyles.list : ""}`} data-edge-fade={apart ? "" : undefined}>
        {!matching.length && query.trim() ? <div className={ownStyles.noResults} role="presentation">{labels.noSearchResults}</div> : null}
        {matching.map((option, index) => {
          const id = optionId(option);
          const on = isOn(option);
          return (
            <button key={id} id={`filter-option-${id}`} type="button" role="option" aria-selected={on} className={s.editorOption}
              data-quick-filter-option={id} {...(statesOnly ? {} : walk.line(index))} onClick={() => choose(option)}>
              <span className={s.editorOptionBox} data-checked={on ? "true" : undefined} aria-hidden="true">
              </span>
              {statesOnly ? <span {...ownWords()}>{option.name}</span>
                : <span className={s.editorChip} style={chipStyle(option.color)}><span className={s.editorChipText} {...ownWords()}>{option.name}</span></span>}
            </button>
          );
        })}
      </div>
      {statesOnly && chosen.size ? (
        <button type="button" className={s.editorOption} data-quick-filter-clear
          onClick={() => onChoose(undefined)}>{labels.sheetClearValue}</button>
      ) : null}
    </div>
  );
}

/**
 * A status filter's choices: a group chosen ticks its options, and its
 * options all chosen tick it; ticking or unticking keeps a group whose
 * options are all ticked as the group ("Done" alone becomes "Complete"),
 * the rest as their options.
 */
function statusChoices(property: DbProperty, chosen: ReadonlySet<string>) {
  const groups = statusGroupColumns(property.config);
  const listed = statusOptionsByOption(property.config);
  const has = (id: string, name?: string) => chosen.has(id) || (name ? chosen.has(name) : false);
  const membersOf = (groupId: string) => listed.filter((option) => statusGroupForOption(property.config, option)?.id === groupId);
  const groupOf = (option: { id: string }) => groups.find((group) => membersOf(group.id).some((member) => member.id === option.id));
  const groupChosen = (group: { id: string; name: string }) => has(group.id, group.name);
  const optionOn = (option: { id: string; name: string }) => {
    const group = groupOf(option);
    return has(option.id, option.name) || (group ? groupChosen(group) : false);
  };
  const groupOn = (group: { id: string; name: string }) => {
    const members = membersOf(group.id);
    return groupChosen(group) || (members.length > 0 && members.every(optionOn));
  };
  // What the list ticks after a change, kept as groups where whole.
  const keep = (ticked: Set<string>, groupsOn: Set<string>) => {
    const next: string[] = [];
    const known = new Set<string>();
    for (const group of groups) {
      known.add(group.id).add(group.name);
      const members = membersOf(group.id);
      for (const member of members) known.add(member.id).add(member.name);
      if (members.length ? members.every((member) => ticked.has(member.id)) : groupsOn.has(group.id)) next.push(group.id);
      else next.push(...members.filter((member) => ticked.has(member.id)).map((member) => member.id));
    }
    // A value the property no longer has stays as it was.
    return [...next, ...[...chosen].filter((value) => !known.has(value))];
  };
  const toggle = (target: { kind: "group" | "option"; id: string }) => {
    const ticked = new Set(listed.filter(optionOn).map((option) => option.id));
    const groupsOn = new Set(groups.filter(groupOn).map((group) => group.id));
    if (target.kind === "group") {
      const group = groups.find((candidate) => candidate.id === target.id)!;
      const on = groupOn(group);
      for (const member of membersOf(group.id)) if (on) ticked.delete(member.id); else ticked.add(member.id);
      if (on) groupsOn.delete(group.id); else groupsOn.add(group.id);
    } else if (ticked.has(target.id)) ticked.delete(target.id);
    else ticked.add(target.id);
    return keep(ticked, groupsOn);
  };
  return { groups, listed, membersOf, optionOn, groupOn, toggle };
}

/**
 * A status filter's values: each group ticked, its mark and name in its
 * color (a "완료" group reads apart from a "완료" option), its options under it
 * with their dots, 8px further in, and "선택 취소" under them. An option
 * standing for its whole group ("내 작업"'s own) is not listed: the group is
 * its tick. Options folded as it opens (statusFilterFolded) wait under "기타
 * 상태 옵션 N개", the status mark before it, a line over it as over "선택 취소"; its
 * press opens them in their groups' places and it leaves. What it folded
 * stays so while it is open, ticks and all.
 *
 * Its first row is lit as it opens, as under a select's search
 * (useFilterListWalk), and with no search to hold the keys the list holds
 * them itself: what it opens in gives it the focus (FILTER_LIST_WITH_KEYS)
 * and a press on a row leaves it there, ↑↓ moving the light and Enter or
 * Space ticking its row. A touch screen's middle window (`inWindow`) leaves
 * the focus where it was.
 */
function StatusFilterChoices({ property, chosen, s, inWindow, onChoose }: {
  property: DbProperty;
  chosen: ReadonlySet<string>;
  /** Its classes, a middle window's with the desktop's (inWindowStyles). */
  s: Readonly<Record<string, string>>;
  inWindow: boolean;
  onChoose(next: string[]): void;
}) {
  const { t } = useTranslation(["propertyCell", "databaseView"]);
  const labels = databaseViewLabels();
  const { groups, membersOf, optionOn, groupOn, toggle } = statusChoices(property, chosen);
  const [folded, setFolded] = useState(() => statusFilterFolded(property.config, chosen));
  const shownOf = (groupId: string) => membersOf(groupId).filter((option) => !folded.has(option.id));
  // Its rows from the top, a group before its options.
  const targets = groups.flatMap((group) => [{ kind: "group" as const, id: group.id }, ...shownOf(group.id).map(({ id }) => ({ kind: "option" as const, id }))]);
  const listRef = useRef<HTMLDivElement>(null), listId = useId();
  const choose = (index: number) => onChoose(toggle(targets[index]!));
  const walk = useFilterListWalk({ listRef, count: targets.length, content: targets.length, onChoose: choose });
  const row = (target: { kind: "group" | "option"; id: string }, on: boolean, content: React.ReactNode, data: Record<string, string>) => {
    const index = targets.findIndex(({ kind, id }) => kind === target.kind && id === target.id);
    return (
      <button key={target.id} id={`${listId}-${index}`} type="button" role="option" aria-selected={on} className={s.editorOption} tabIndex={inWindow ? undefined : -1}
        data-nested={target.kind === "option" ? "true" : undefined} {...walk.line(index)} onClick={() => choose(index)} {...data}>
        <span className={s.editorOptionBox} data-checked={on ? "true" : undefined} aria-hidden="true">
        </span>
        {content}
      </button>
    );
  };
  // The first it had folded is lit, and the keys go to the list from the row that leaves.
  const unfold = () => {
    const all = groups.flatMap((group) => [group.id, ...membersOf(group.id).map(({ id }) => id)]);
    walk.light(all.findIndex((id) => folded.has(id)));
    setFolded(new Set());
    if (!inWindow) listRef.current?.focus({ preventScroll: true });
  };
  const keys = inWindow ? {} : {
    tabIndex: 0, "data-filter-list-keys": "", "aria-activedescendant": walk.litIndex < 0 ? undefined : `${listId}-${walk.litIndex}`,
    onKeyDown: walk.onKeyDown,
    onMouseDown: (event: MouseEvent) => { event.preventDefault(); listRef.current?.focus({ preventScroll: true }); },
  };
  return (
    <div className={s.editorOptions}>
      <div role="listbox" aria-multiselectable="true" aria-label={labels.filterValueFor(property.name)} className={`${s.editorStatusList} ${ownStyles.statusList}`}
        ref={listRef} {...keys}>
        {groups.map((group, index) => {
          const key = statusGroupLabelKey(groups, group);
          return (
            <Fragment key={group.id}>
              {row({ kind: "group", id: group.id }, groupOn(group),
                <StatusGroupLabel stage={statusStageOf(index, groups.length)} color={group.color} label={key ? t(`propertyCell:${key}`) : group.name} />,
                { "data-quick-filter-status-group": group.id })}
              {shownOf(group.id).map((option) => row({ kind: "option", id: option.id }, optionOn(option),
                <span className={s.editorChip} style={chipStyle(option.color)} data-status-chip=""><span className={s.editorChipText} {...ownWords()}>{option.name}</span></span>,
                { "data-quick-filter-option": option.id }))}
            </Fragment>
          );
        })}
      </div>
      {folded.size ? (
        <button type="button" className={`${s.editorClear} ${ownStyles.folded}`} onClick={unfold} data-quick-filter-folded="">
          <PropertyTypeIcon type="status" size="regular" />{t("databaseView:otherStatusOptions", { count: folded.size })}
        </button>
      ) : null}
      <button type="button" className={s.editorClear} onClick={() => onChoose([])} data-quick-filter-clear="">
        {t("databaseView:clearSelection")}
      </button>
    </div>
  );
}
