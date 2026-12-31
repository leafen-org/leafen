import { type ComponentProps, type RefObject, useRef } from "react";
import { useTranslation } from "react-i18next";
import { PeopleSearchFailed, type PeopleSearch } from "@/components/people/PeopleSearchFailed";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SelfMark } from "@/components/people/SelfMark";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { personDistinction } from "@/lib/peopleDirectory";
import { ownWords } from "@/lib/textDirection";
import type { DbProperty } from "@/lib/types";
import { CheckIcon, XMarkIcon } from "../icons";
import { PhoneSheet, PhoneSheetGroup } from "../shell/PhoneSheet";
import styles from "./databaseSheet";
import { personLabel } from "./people";
import { PeoplePickerEmpty } from "./PeoplePickerEmpty";
import { templateMe } from "./PersonBadge";
import { CellMenuPortal } from "./PropertyCellMenu";
import sheet from "./PropertyPeopleSheet.module.css";
import { PickerOpened } from "./PropertySelectPicker";

/**
 * A person cell's open picker: the people chosen and the search in one
 * field, then the people to choose, in the cell's window or a touch screen's
 * sheet. It is there only while the cell is open.
 */
export function PropertyPeoplePicker({ prop, ids, selected, options, readerId, currentId, query, onQuery, search, searchRef, triggerRef,
  session, invitePageId, onPick, onRemove, onClose, onInvited }: {
  prop: DbProperty;
  ids: readonly string[];
  selected: ReadonlySet<string>;
  options: readonly { id: string; label: string; description: string }[];
  readerId?: string;
  /** Whose row of the list is the reader's own. */
  currentId: string;
  query: string;
  onQuery: (query: string) => void;
  /** The search for what is typed, said in the list when it couldn't be made. */
  search: PeopleSearch;
  searchRef: RefObject<HTMLInputElement | null>;
  triggerRef: RefObject<HTMLButtonElement | null>;
  session: ComponentProps<typeof PeoplePickerEmpty>["session"];
  invitePageId: string;
  onPick: (personId: string) => void;
  onRemove: (personId: string, how?: { quietly?: boolean }) => void;
  onClose: () => void;
  onInvited: NonNullable<ComponentProps<typeof PeoplePickerEmpty>["onInvited"]>;
}) {
  const { t } = useTranslation("propertyCell");
  const { touch } = useSidebarLayout(true);
  const listRef = useRef<HTMLDivElement>(null);
  // The keys and the pointer light the people: opened, or its search
  // emptied, none is lit and ↓ lights the first, ↑ the last, going round;
  // what is typed lights the first found; Enter picks the lit one, with none
  // lit nothing; the pointer lights the one it moves onto, after the arrows
  // only once it moves into another (`pointerHover`). A pick empties the
  // search.
  const picker = useNativeAutocomplete({ items: options, query, onQuery,
    keyOf: (person) => person.id, textOf: (person) => person.label, inputRef: searchRef, listRef,
    onPick: (person) => onPick(person.id), onClose,
    highlightFirst: query.trim().length > 0, commitTab: false, label: t("propertyCell:searchOrganizationPeople") });
  const lit = picker.state.selectionManager.isFocused ? picker.activeKey : null;

  // A face and its name as the field holds it: 24 and 16px on a touch screen's sheet, 20 in the window.
  const chipFace = touch ? 24 : 20, rowFace = touch ? 28 : 20;
  // The people chosen stand in the field before what's typed.
  const field = (
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
    <div className={styles.selectField} data-people-field="" onClick={() => searchRef.current?.focus()}>
      {ids.map((id) => {
        // A chip names the person alone, the reader too (no "(나)").
        const name = personLabel(id, readerId, false);
        return (
          <span key={id} className={styles.pickedPerson} data-selected-person={id}>
            <PersonAvatar userId={id} name={name} size={chipFace} />{name}
            <button type="button" className={styles.chipRemove} aria-label={t("propertyCell:removeOption", { name })}
              onClick={(event) => { event.stopPropagation(); onRemove(id); }}><XMarkIcon size={touch ? "small" : "micro"} aria-hidden="true" /></button>
          </span>
        );
      })}
      <input
        {...picker.inputProps}
        ref={searchRef}
        className={styles.selectFieldInput}
        data-cell-picker-search=""
        type="search"
        placeholder={ids.length ? undefined : t("propertyCell:searchPeopleOrGroups")}
        onKeyDown={(event) => {
          // Backspace in an empty field takes the last chosen person back.
          if (event.key === "Backspace" && !query && ids.length > 0) {
            event.preventDefault();
            onRemove(ids[ids.length - 1], { quietly: true });
            return;
          }
          // Enter with no one lit picks no one and leaves the list open.
          if (fieldEnter(event) && lit == null) {
            event.preventDefault();
            return;
          }
          picker.inputProps.onKeyDown?.(event);
        }}
      />
    </div>
  );
  // "원하는 만큼 선택" over the people, or "1개 선택" where one may be chosen.
  const pickText = t(prop.config?.limit === 1 ? "propertyCell:pickOnePerson" : "propertyCell:pickAnyPeople");
  const pickLabel = <div className={styles.propMenuLabel}>{pickText}</div>;
  const empty = options.length === 0 && !search.failed ? (
    <PeoplePickerEmpty query={query} label={touch ? undefined : pickLabel} invitePageId={invitePageId} session={session}
      onInvited={onInvited} />
  ) : null;
  const searchFailed = <PeopleSearchFailed search={search} />;
  const listBox = (
    <div {...picker.listBoxProps} ref={listRef} className={styles.peopleList} data-people-list=""
      aria-multiselectable={prop.config?.limit !== 1}>
      {options.map((person) => (
        <NativePickerOption
          key={person.id}
          itemKey={person.id}
          state={picker.state}
          tabIndex={-1}
          className={styles.peopleOption}
          aria-selected={selected.has(person.id)}
          data-selected={selected.has(person.id) ? "true" : undefined}
        >
          {({ labelProps }) => <>
          <PersonAvatar className={styles.personAvatar} userId={person.id} name={person.label} size={rowFace} />
          {/* The reader's own row reads "〈이름〉(나)", a name alone otherwise. */}
          <span className={styles.peopleOptionText}>
            <span {...labelProps} {...ownWords()}>{person.label}{person.id === currentId ? <SelfMark className={styles.peopleOptionMe} text={t("propertyCell:youMark")} /> : null}</span>
            {person.id === templateMe ? <span>{person.description}</span> : null}
            {person.id !== templateMe && person.id !== currentId && personDistinction(person.id)
              ? <span {...ownWords()}>{personDistinction(person.id)}</span> : null}
          </span>
          {selected.has(person.id) && <span className={styles.check}><CheckIcon size="small" aria-hidden="true" /></span>}
          </>}
        </NativePickerOption>
      ))}
    </div>
  );

  // A touch screen's is a phone sheet "〈속성〉": half the screen, the field in a group of its own
  // (17px, not focused), then "원하는 만큼 선택" over the people, each a 45px row of a 28px face and a 16px name;
  // a pick leaves it open, the chosen one in the field.
  if (touch) {
    return (
      <TouchSheetLayout>
        <PhoneSheet size="half" title={prop.name} label={t("propertyCell:editPersonProperty")} tone="settings"
          onClose={onClose} data={{ "data-people-sheet": "" }}>
          <PhoneSheetGroup className={sheet.field}>{field}</PhoneSheetGroup>
          {empty ? <PhoneSheetGroup label={pickText}>{empty}</PhoneSheetGroup>
            : <PhoneSheetGroup label={pickText} className={sheet.people}>{listBox}{searchFailed}</PhoneSheetGroup>}
        </PhoneSheet>
        <PickerOpened triggerRef={triggerRef} />
      </TouchSheetLayout>
    );
  }
  return (
    <CellMenuPortal
      triggerRef={triggerRef}
      onClose={onClose}
      ariaLabel={t("propertyCell:editPersonProperty")}
      className={styles.peopleMenu}
      backdropClassName={styles.menuBackdrop}
      width={240}
      cover
      tabLeavesCell
      onKeyDown={(event) => {
        if (!fieldEscape(event)) return;
        event.preventDefault();
        onClose();
      }}
    >
      {field}
      {empty ?? <>{pickLabel}{listBox}{searchFailed}</>}
    </CellMenuPortal>
  );
}
