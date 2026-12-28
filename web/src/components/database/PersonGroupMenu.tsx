import { useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { PeopleSearchFailed, usePeopleSearch } from "@/components/people/PeopleSearchFailed";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SelfMark } from "@/components/people/SelfMark";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import { scheduleOrganizationPeopleTypeahead } from "@/lib/typeaheadSearch";
import type { OrganizationProfile } from "@/lib/types";
import { NativePickerOption } from "@/lib/nativeAutocomplete";
import { confirmAction } from "../ConfirmActionDialog";
import { personLabel } from "./people";
import { CellMenuPortal } from "./PropertyCellMenu";
import { organizationProfilePersonLabel, personOptionMatches } from "./PropertyPeopleCell";
import { PeoplePickerEmpty } from "./PeoplePickerEmpty";
import { capturePropertyCellRequest, type PropertyCellEnvironment } from "./propertyCellTypes";
import styles from "./databaseSheet";
import menuStyles from "./PersonGroupMenu.module.css";
import { useGroupAddPicker } from "./useGroupAddPicker";

/**
 * The workspace's people for a person's group: the reader first as
 * "〈이름〉(나)", searched as typed, 240 wide, its left on what opened it, `gap`
 * under it; one with a group already (`has`) says "그룹이 이미 존재합니다.", the list
 * staying open; with no one to list it says "결과 없음", offering no invite.
 * Its keys are useGroupAddPicker's; it opens with the search taking the
 * caret and closes as `onClose` says.
 */
export function PersonGroupMenu({ environment, triggerRef, gap, ariaLabel, has, onPick, onClose }: {
  environment: PropertyCellEnvironment;
  triggerRef: RefObject<HTMLElement | null>;
  gap: number;
  ariaLabel: string;
  has(personId: string): boolean;
  onPick(personId: string): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["propertyCell", "tableView"]);
  const { snapshot, operations, context } = environment;
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<OrganizationProfile[]>([]);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const currentId = snapshot.userId || "local-user";
  const searchKey = query.trim().toLowerCase();
  const lookup = usePeopleSearch(searchKey);

  useEffect(() => focusOpenedField(() => searchRef.current), []);

  useEffect(() => {
    if (!snapshot.organization?.id) return;
    const request = capturePropertyCellRequest(context);
    const cancel = scheduleOrganizationPeopleTypeahead({ organizationId: snapshot.organization.id, query: searchKey, limit: 12 }, {
      search: (input, options) => operations.searchPeople(input, options, context),
      onResult: (result) => { if (request.isCurrent()) { setFound(result.people ?? []); lookup.settled(false); } },
      onError: () => { if (request.isCurrent()) lookup.settled(true); },
    });
    return () => { request.abort(); cancel(); };
  }, [context, lookup.settled, lookup.turn, operations, searchKey, snapshot.organization?.id]);

  const people = useMemo(() => {
    const listed = new Map<string, string>();
    const add = (id: string | undefined | null, label: string, description: string) => {
      const personId = id?.trim();
      if (personId && !listed.has(personId) && personOptionMatches(label, description, personId, searchKey)) listed.set(personId, label);
    };
    add(currentId, personLabel(currentId, snapshot.userId ?? undefined, false), t("propertyCell:you"));
    for (const profile of [...found, ...snapshot.organizationProfiles]) {
      add(profile.userId, organizationProfilePersonLabel(profile), profile.email?.trim() ?? "");
    }
    return [...listed].slice(0, 12).map(([id, label]) => ({ id, label }));
  }, [currentId, found, searchKey, snapshot.organizationProfiles, snapshot.userId, t]);

  const picker = useGroupAddPicker({ open: true, rows: people, query, onQuery: setQuery, onClose, inputRef: searchRef, listRef,
    label: t("propertyCell:searchOrganizationPeople"), onPick: (person) => {
      if (has(person.id)) { void confirmAction({ message: t("tableView:groupExists"), confirmLabel: t("tableView:groupExistsOk"), cancelLabel: null }); return; }
      onPick(person.id);
    } });

  return (
    <CellMenuPortal triggerRef={triggerRef} onClose={onClose} ariaLabel={ariaLabel} className={`${styles.peopleMenu} ${menuStyles.groupPeopleMenu}`}
      backdropClassName={styles.menuBackdrop} width={240} gap={gap} halfHigh
      onKeyDown={(event) => { if (fieldEscape(event)) { event.preventDefault(); onClose(); } }}>
      {/* A box of its own, not a property picker's strip. */}
      <div className={styles.peopleSearchBox}>
        <input {...picker.inputProps} ref={searchRef} className={styles.peopleSearch} type="text"
          placeholder={t("propertyCell:searchPersonOrGroup")} aria-label={t("propertyCell:searchOrganizationPeople")} />
      </div>
      <div {...picker.listBoxProps} ref={listRef} className={styles.peopleList}>
        {people.length === 0 ? lookup.failed ? null : <PeoplePickerEmpty query={query} />
          : people.map((person) => (
            <NativePickerOption key={person.id} itemKey={person.id} state={picker.state} tabIndex={-1} className={styles.peopleOption}>
              {({ labelProps }) => <>
                <PersonAvatar className={styles.personAvatar} userId={person.id} name={person.label} size={20} />
                <span className={styles.peopleOptionText}>
                  <span {...labelProps}>{person.label}{person.id === currentId ? <SelfMark className={styles.peopleOptionMe} text={t("propertyCell:youMark")} /> : null}</span>
                </span>
              </>}
            </NativePickerOption>
          ))}
      </div>
      <PeopleSearchFailed search={lookup} />
    </CellMenuPortal>
  );
}
