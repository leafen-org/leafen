import { type RefObject, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import sheet from "@/components/database/databaseSheet";
import { findInvitedPeople, PeoplePickerEmpty } from "@/components/database/PeoplePickerEmpty";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SelfMark } from "@/components/people/SelfMark";
import { ReadFailed } from "@/components/ReadFailed";
import { XMarkIcon } from "@/icons/leafen";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { INVITED_PERSON_STATUS } from "@/lib/organizationPeopleSearch";
import { personLabel } from "@/lib/peopleDirectory";
import { ownWords } from "@/lib/textDirection";
import { scheduleOrganizationPeopleTypeahead } from "@/lib/typeaheadSearch";
import type { OrganizationProfile } from "@/lib/types";
import type { Session } from "@/types";
import type { PageVerification } from "@/wikiWire.generated";
import styles from "./PageVerification.module.css";

type Owners = PageVerification["owners"];

/** An owner of a verification as they are named, one whose account is gone too. */
export const ownerName = (owner: Owners[number]) => owner.name || owner.email || personLabel(owner.userId, undefined, false);

/**
 * The "인증됨" menu's "소유자" screen: the people picker a person property and a to-do's
 * assignees have (PropertyPeopleCell, TodoAssigneePicker) — the owners as
 * chips before what's typed, each taken away by its "×" while more than one
 * stays (the last one's takes nothing), the typing in the field from the
 * start; under it "원하는 만큼 선택" over the workspace's people not yet
 * owners, the reader as "〈이름〉(나)",
 * none lit until ↓ or what is typed, which lights the first it finds. A pick
 * makes them an owner, the field emptied and the screen staying; Backspace in
 * an empty field takes the last owner back. With no one left to offer it
 * reads as those pickers do (PeoplePickerEmpty), its invite only for people
 * the workspace already has, whom it makes owners.
 */
export function PageVerificationOwners({ session, organizationId, workspaceId, pageId, owners, editable, menuRef, onOwners }: {
  session: Session;
  organizationId?: string;
  workspaceId?: string;
  /** The page its invite shares. */
  pageId: string;
  owners: Owners;
  editable: boolean;
  menuRef: RefObject<HTMLDivElement | null>;
  onOwners(next: Owners): void;
}) {
  const { t } = useTranslation(["pageHeader", "propertyCell"]);
  const [query, setQuery] = useState("");
  const [people, setPeople] = useState<{ key: string; list: OrganizationProfile[] } | null>(null);
  const [peopleFailed, setPeopleFailed] = useState(false), [peopleTurn, setPeopleTurn] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const searching = editable && Boolean(organizationId);
  const key = query.trim();
  const me = session.user.id;

  useEffect(() => {
    if (!searching || !organizationId) return undefined;
    // Its workspace's people, as a person cell's (organization_people_workspace.go).
    const search = (input: Parameters<typeof api.searchOrganizationPeople>[1], options?: { signal?: AbortSignal }) =>
      api.searchOrganizationPeople(session, { ...input, ...(workspaceId ? { workspaceId } : {}) }, options);
    return scheduleOrganizationPeopleTypeahead({ organizationId, query: key, limit: 12 }, {
      search, onResult: (result) => { setPeople({ key, list: result.people ?? [] }); setPeopleFailed(false); },
      onError: () => { setPeople({ key, list: [] }); setPeopleFailed(true); },
    });
  }, [key, organizationId, peopleTurn, searching, session, workspaceId]);

  const candidates = (people?.key === key ? people.list : []).filter((person) => person.userId
    && person.status !== INVITED_PERSON_STATUS && !owners.some((owner) => owner.userId === person.userId));
  const add = (added: Owners) => { setQuery(""); onOwners([...owners, ...added]); };
  // The last owner stays: its "×" is drawn as every chip's, and takes nothing.
  const take = (userId: string) => { if (owners.length > 1) onOwners(owners.filter((owner) => owner.userId !== userId)); };
  const picker = useNativeAutocomplete({ items: candidates, query, onQuery: setQuery, inputRef, listRef,
    popoverRef: menuRef, label: t("verify.addOwner"), commitTab: false, highlightFirst: key.length > 0, open: searching,
    keyOf: (person) => person.userId!, textOf: (person) => person.displayName || person.email || person.userId!,
    onPick: (person) => add([{ userId: person.userId!, name: person.displayName ?? "", email: person.email ?? "" }]) });
  const lit = picker.state.selectionManager.isFocused ? picker.activeKey : null;
  // Only addresses the workspace's people already have are invited from here: an owner is one of them.
  const searchPeople = (input: Parameters<typeof api.searchOrganizationPeople>[1]) =>
    api.searchOrganizationPeople(session, { ...input, ...(workspaceId ? { workspaceId } : {}) }, {});
  const admit = async (emails: string[]) =>
    (await findInvitedPeople(searchPeople, organizationId, emails)).length >= new Set(emails.map((email) => email.toLowerCase())).size;
  const label = <div className={sheet.propMenuLabel}>{t("propertyCell:pickAnyPeople")}</div>;

  return (
    <div className={`${sheet.peopleMenu} ${styles.ownersPicker}`} data-page-verification-owners>
      {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions */}
      <div className={sheet.selectField} onClick={() => inputRef.current?.focus()}>
        {owners.map((owner) => (
          <span key={owner.userId} className={sheet.pickedPerson} data-verification-owner={owner.userId}>
            <PersonAvatar userId={owner.userId} name={ownerName(owner)} size={20} />{ownerName(owner)}
            {editable ? (
              <button type="button" className={sheet.chipRemove} aria-label={t("verify.removeOwner", { name: ownerName(owner) })}
                onClick={(event) => { event.stopPropagation(); take(owner.userId); }}><XMarkIcon size="micro" aria-hidden="true" /></button>
            ) : null}
          </span>
        ))}
        {searching ? (
          <input {...picker.inputProps} ref={inputRef} className={sheet.selectFieldInput} type="search" autoFocus
            placeholder={owners.length ? undefined : t("propertyCell:searchPeopleOrGroups")}
            onKeyDown={(event) => {
              // Backspace in an empty field takes the last owner back, one staying;
              // Enter picks the lit one, with none lit nothing.
              if (event.key === "Backspace" && !query && owners.length > 0) {
                event.preventDefault();
                take(owners[owners.length - 1].userId);
                return;
              }
              if (fieldEnter(event) && lit == null) {
                event.preventDefault();
                return;
              }
              picker.inputProps.onKeyDown?.(event);
            }} />
        ) : null}
      </div>
      {!searching ? null : candidates.length ? <>{label}
        <div {...picker.listBoxProps} ref={listRef} className={sheet.peopleList} aria-multiselectable>
          {candidates.map((person) => (
            <NativePickerOption key={person.userId} itemKey={person.userId!} state={picker.state} tabIndex={-1}
              className={sheet.peopleOption} aria-selected={false}>
              {({ labelProps }) => <>
                <PersonAvatar className={sheet.personAvatar} userId={person.userId!} name={person.displayName ?? ""} size={20} />
                <span className={sheet.peopleOptionText}>
                  <span {...labelProps} {...ownWords()}>{person.displayName || person.email || person.userId}
                    {person.userId === me ? <SelfMark className={sheet.peopleOptionMe} text={t("propertyCell:youMark")} /> : null}</span>
                </span>
              </>}
            </NativePickerOption>
          ))}
        </div></> : people?.key === key && !peopleFailed ? (
        <PeoplePickerEmpty query={query} label={label} invitePageId={pageId} session={session} admit={admit}
          onInvited={(emails) => void findInvitedPeople(searchPeople, organizationId, emails).then((found) => {
            const fresh = found.filter((userId) => !owners.some((owner) => owner.userId === userId));
            if (fresh.length) add(fresh.map((userId) => ({ userId, name: "", email: "" })));
          })} />
      ) : null}
      {peopleFailed ? <ReadFailed message={t("verify.peopleLoadFailed")} onRetry={() => setPeopleTurn((turn) => turn + 1)} /> : null}
    </div>
  );
}
