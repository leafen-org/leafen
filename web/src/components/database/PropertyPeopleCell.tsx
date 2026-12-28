import { useContext, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { usePeopleSearch } from "@/components/people/PeopleSearchFailed";
import { scheduleOrganizationPeopleTypeahead } from "@/lib/typeaheadSearch";
import type { DbProperty, OrganizationProfile, Page } from "@/lib/types";
import { normalizePersonIds, personLabel } from "./people";
import { PersonBadge, templateMe } from "./PersonBadge";
import { Plus } from "../icons";
import { pickerFilledFromCell } from "./cellFilledPicker";
import { openEditorFromCellBackground } from "./PropertyCellMenu";
import { capturePropertyCellRequest, type PropertyCellEnvironment, type PropertyCellPresentation } from "./propertyCellTypes";
import { FieldPagesContext } from "@/components/editor/mentionSnapshotContext";
import { findInvitedPeople, pickerSession } from "./PeoplePickerEmpty";
import { PropertyPeoplePicker } from "./PropertyPeoplePicker";
import { inviteMentionDoneText } from "../page/InviteAndMentionPanel";
import styles from "./databaseSheet";
import { organizationRoleLabel, organizationStatusLabel } from "@/lib/peopleDirectory";
import { invitedPeopleValues, type InvitedAccounts } from "@/lib/workspacePeopleDirectory";
import { valueAsRead } from "./valueAsRead";
import { restoreFocusUnlessChosen } from "./tableCellKeys";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { peopleAnsweredFor, personTextHolds } from "@/lib/peopleSearchAnswer";

export function PeopleReadonly({ value, userId, snapshot }: {
  value: unknown;
  userId?: string | null;
  snapshot: PropertyCellEnvironment["snapshot"];
}) {
  const ids = Array.from(new Set(normalizePersonIds(value, {
    maxNodes: snapshot.formulaBounds.rollup.maxPersonNodes,
    maxDepth: snapshot.formulaBounds.rollup.maxPersonDepth,
    maxEntries: snapshot.formulaBounds.rollup.maxPeopleEntries,
  })));
  return (
    <span className={styles.peopleReadonly}>
      {ids.map((id) => <PersonBadge key={id} id={id} currentUserId={userId} />)}
      {ids.length === 0 && <span className={styles.cellEmpty}>&nbsp;</span>}
    </span>
  );
}

export function organizationProfilePersonLabel(profile: OrganizationProfile) {
  return profile.displayName?.trim()
    || profile.email?.trim()
    || profile.userId?.trim()
    || i18next.t("propertyCell:person");
}

function organizationProfilePersonDescription(profile: OrganizationProfile) {
  const parts = [
    profile.email?.trim(),
    profile.organizationRole
      ? i18next.t("propertyCell:roleInOrganization", { role: organizationRoleLabel(profile.organizationRole) })
      : null,
    profile.status && profile.status !== "active" ? organizationStatusLabel(profile.status) : null,
  ].filter(Boolean);
  return parts.join(" - ") || i18next.t("propertyCell:orgPersonFallback");
}

export function personOptionMatches(label: string, description: string, userId: string, query: string) {
  if (!query) return true;
  // Each word read as search reads it (personTextHolds): "nguyen" finds "Nguyễn".
  const haystack = `${label} ${description} ${userId}`;
  return query.split(/\s+/).filter(Boolean).every((token) => personTextHolds(haystack, token));
}

export function PropertyPeopleCell({ row, prop, snapshot, operations, context }: {
  row: Page;
  prop: DbProperty;
  presentation?: PropertyCellPresentation;
} & PropertyCellEnvironment) {
  const { t } = useTranslation(["propertyCell", "common", "topBar"]);
  const [open, setOpen] = useState(false);
  const readOnly = useCellReadOnly();
  const [query, setQuery] = useState("");
  const [searchedPeople, setSearchedPeople] = useState<{ key: string; people: OrganizationProfile[] }>({ key: "", people: [] });
  const triggerRef = useRef<HTMLButtonElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const { touch } = useSidebarLayout(true);
  const currentId = snapshot.userId || "local-user";
  const ids = Array.from(new Set(normalizePersonIds(valueAsRead(row, prop), {
    maxNodes: snapshot.formulaBounds.rollup.maxPersonNodes,
    maxDepth: snapshot.formulaBounds.rollup.maxPersonDepth,
    maxEntries: snapshot.formulaBounds.rollup.maxPeopleEntries,
  })));
  const selected = new Set(ids);
  const searchKey = query.trim().toLowerCase();
  const lookup = usePeopleSearch(searchKey);
  // Its invite shares the row's page alone, from a view's cell too.
  const fieldPages = useContext(FieldPagesContext);
  const session = pickerSession(fieldPages?.moveContext.session, snapshot.userId);
  const invitePageId = row.id;

  // The picker's search takes the keys: a person cell pressed, what is typed goes into its search. A touch
  // screen's sheet leaves it unfocused, no keyboard rising until the field is pressed.
  useEffect(() => {
    if (!open || touch || pickerFilledFromCell(triggerRef.current)) return;
    return focusOpenedField(() => searchRef.current);
  }, [open, touch]);

  useEffect(() => {
    if (!snapshot.organization?.id) {
      setSearchedPeople({ key: "", people: [] });
      return;
    }
    if (!open) return;
    // The people found answer the search, whatever rows changed meanwhile:
    // the table's ways are its latest (cellTakesLatestWays), the search not
    // started again for a row's change.
    const request = capturePropertyCellRequest(context);
    const cancel = scheduleOrganizationPeopleTypeahead({
      organizationId: snapshot.organization.id,
      query: searchKey,
      limit: 12,
    }, {
      search: (input, options) => operations.searchPeople(input, options, context),
      onResult: (result) => {
        if (request.signal.aborted) return;
        setSearchedPeople({ key: searchKey, people: result.people ?? [] });
        lookup.settled(false);
      },
      onError: () => { if (!request.signal.aborted) lookup.settled(true); },
    });
    return () => { request.abort(); cancel(); };
  }, [context, lookup.settled, lookup.turn, open, operations, searchKey, snapshot.organization?.id]);

  const chosenKey = ids.join("\u0000");
  const peopleOptions = useMemo(() => {
    const chosen = new Set(chosenKey ? chosenKey.split("\u0000") : []);
    const answered = peopleAnsweredFor(searchedPeople, searchKey);
    const options = new Map<string, { id: string; label: string; description: string }>();
    // The people chosen stand only as chips in the field, out of the list.
    const addOption = (id: string | undefined | null, label: string, description: string) => {
      const normalizedId = id?.trim();
      if (!normalizedId || options.has(normalizedId) || chosen.has(normalizedId)) return;
      if (!answered.has(normalizedId) && !personOptionMatches(label, description, normalizedId, searchKey)) return;
      options.set(normalizedId, { id: normalizedId, label, description });
    };
    if (snapshot.templateValues) {
      addOption(templateMe, t("propertyCell:templateValue.me"), t("propertyCell:templateValue.whenDuplicated"));
    }
    addOption(currentId, personLabel(currentId, snapshot.userId ?? undefined, false), t("propertyCell:you"));
    // The people the last search found stay, narrowed to what is typed, while
    // the next search is on its way and when the list opens again.
    for (const profile of [...searchedPeople.people, ...snapshot.organizationProfiles]) {
      addOption(profile.userId, organizationProfilePersonLabel(profile), organizationProfilePersonDescription(profile));
    }
    return Array.from(options.values()).slice(0, 12);
  }, [chosenKey, currentId, searchKey, searchedPeople, snapshot.organizationProfiles, snapshot.templateValues, snapshot.userId, t]);

  function commit(next: string[]) {
    void operations.setValue(row.id, prop, next.length ? next : null, context);
  }

  // The creator a property defaults to stands while the row names no one:
  // taken off, it stays, and a notice says to add someone in its place;
  // Backspace leaves it as it is.
  const stored = row.properties?.[prop.id];
  const namesNoOne = Array.isArray(stored) ? stored.length === 0 : stored == null || stored === "";
  const standsByDefault = (personId: string) => prop.config?.defaultCreator === true && namesNoOne && personId === row.createdBy;

  // A property limited to one person takes the one picked in place of its
  // own, as a relation limited to one page does.
  function togglePerson(personId: string) {
    commit(selected.has(personId) ? ids.filter((id) => id !== personId) : prop.config?.limit === 1 ? [personId] : [...ids, personId]);
  }

  // Whoever was invited goes in at once:
  // someone with an account as themselves, someone without one named by the
  // address until they join, with "〈주소〉님을 초대했습니다.".
  async function chooseInvited(emails: string[], accounts: InvitedAccounts) {
    operations.notify(inviteMentionDoneText(emails), "success");
    const found = await findInvitedPeople((input) => operations.searchPeople(input, {}, context), snapshot.organization?.id, emails);
    // Whom the invite couldn't put in is said, not left out quietly.
    const named = session ? await invitedPeopleValues(session, context.workspaceId, emails, accounts).catch(() => {
      operations.notify(t("topBar:inviteMention.notPlaced"), "error");
      return [];
    }) : [];
    const fresh = [...new Set([...found, ...named])].filter((personId) => !selected.has(personId));
    if (!fresh.length) return;
    setQuery("");
    commit(prop.config?.limit === 1 ? [fresh[0]] : [...ids, ...fresh]);
  }

  function removePerson(personId: string, { quietly = false } = {}) {
    if (!standsByDefault(personId)) togglePerson(personId);
    else if (!quietly) operations.notify(t("propertyCell:defaultPersonStays"), "info");
  }

  function closeMenu(restoreFocus = false) {
    setOpen(false);
    setQuery("");
    if (restoreFocus) restoreFocusUnlessChosen(triggerRef.current);
  }

  return (
    <div className={styles.peopleCell}>
      <div
        className={styles.personChips}
        role="group"
        aria-label={prop.name}
        data-empty={ids.length === 0 ? "true" : undefined}
        onClick={(event) => openEditorFromCellBackground(event, () => setOpen(!readOnly))}
      >
        {ids.length > 0 && <span className={styles.valueMark}>{ids.map((id) => (
          <PersonBadge key={id} id={id} currentUserId={snapshot.userId} />
        ))}</span>}
        {ids.length === 0 && <span className={styles.cellEmpty}>&nbsp;</span>}
        <button
          ref={triggerRef}
          type="button"
          className={styles.propertyCellEditTrigger}
          aria-label={t("propertyCell:editPeople", { name: prop.name })}
          aria-haspopup="dialog"
          aria-expanded={open}
          {...readOnlyStop(readOnly)}
          onClick={() => setOpen(!readOnly)}
        >
          <Plus size="tiny" aria-hidden="true" />
        </button>
      </div>
      {/* Its picker is there while it is open alone, as a relation cell's (PropertyRelationCellView). */}
      {open && !readOnly ? (
        <PropertyPeoplePicker prop={prop} ids={ids} selected={selected} options={peopleOptions} readerId={snapshot.userId ?? undefined} currentId={currentId}
          query={query} onQuery={setQuery} search={lookup} searchRef={searchRef} triggerRef={triggerRef} session={session} invitePageId={invitePageId}
          onPick={(personId) => { setQuery(""); togglePerson(personId); }} onRemove={removePerson} onClose={() => closeMenu(true)}
          onInvited={(emails, accounts) => void chooseInvited(emails, accounts)} />
      ) : null}
    </div>
  );
}
