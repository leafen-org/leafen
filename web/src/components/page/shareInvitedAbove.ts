import { useEffect, useState } from "react";
import type { TFunction } from "i18next";
import {
  publicMutationPrincipalTypes, type PublicMutationInheritedGroup, type PublicMutationInheritedPerson, type PublicMutationOtherAccess, type PublicMutationState,
} from "@/publicMutationWire.generated";
import { listNames } from "@/lib/listNames";
import { sharePermissionLabel, shareRoleRank } from "./TopBarSharePermissionPicker";
import { shareParentTitle, shareTeamspaceName } from "./topBarShareModel";

/** Someone the page has from a page above it, or from its teamspace, and the row of the share window they are under. */
export type InvitedAbove = { group: PublicMutationInheritedGroup; person: PublicMutationInheritedPerson };

const accountOf = (person: PublicMutationInheritedPerson) => person.userId
  || (person.principalType === publicMutationPrincipalTypes.user ? person.principalId : "");

/** Those a share was made or changed for who have as much or more another way (the answer's alreadyHas): what they have, and from where. */
export function alreadyHasWords(kept: readonly { label: string; has: PublicMutationOtherAccess }[], t: TFunction) {
  const [one] = kept;
  if (!one) return "";
  if (kept.length > 1) return t("topBar:toast.alreadyHaveAccess", { name: listNames(kept.map(({ label }) => label), t) });
  const { source, label, role, database } = one.has;
  return t("topBar:toast.alreadyHasAccess", { name: one.label, role: sharePermissionLabel(role, t),
    title: source === "page" ? shareParentTitle({ title: label, database }) : source === "teamspace" ? shareTeamspaceName(label) : label });
}

/** Each of them once, at the widest they have, the nearest page's where two give as much; none with a line of the page's own. */
export function invitedAboveOf(state: PublicMutationState | null, more: Readonly<Record<string, readonly PublicMutationInheritedPerson[]>> = {}): InvitedAbove[] {
  const own = new Set(state?.permissions.flatMap(({ principalType, principalId, principalUserId }) => [
    `${principalType}:${principalId}`, ...(principalUserId ? [`${publicMutationPrincipalTypes.user}:${principalUserId}`] : [])]));
  const widest = new Map<string, InvitedAbove>();
  for (const group of state?.inheritedGroups ?? []) for (const person of more[group.pageId] ?? group.people) {
    const account = accountOf(person), key = account ? `${publicMutationPrincipalTypes.user}:${account}` : `${person.principalType}:${person.principalId}`;
    const held = widest.get(key);
    if (!own.has(key) && (!held || shareRoleRank(person.role) > shareRoleRank(held.person.role))) widest.set(key, { group, person });
  }
  return [...widest.values()];
}

/**
 * The people a page has from above it, for the invite field: found by what is
 * typed they have the page already, so they are listed as shared with, not
 * among those to invite. A row's people past the ones the window read are read
 * once something is typed.
 */
export function useInvitedAbove(state: PublicMutationState | null, typed: boolean,
  loadPeople: (pageAboveId: string) => Promise<PublicMutationInheritedPerson[]>): InvitedAbove[] {
  const [more, setMore] = useState<{ of: string; people: Readonly<Record<string, readonly PublicMutationInheritedPerson[]>> }>({ of: "", people: {} });
  // Read again for another page, and after a change of this one's sharing.
  const of = state ? `${state.pageId} ${state.revision}` : "";
  const long = typed ? (state?.inheritedGroups ?? []).filter(group => group.count > group.people.length).map(group => group.pageId).join(" ") : "";
  useEffect(() => {
    if (!long) return;
    let gone = false;
    for (const id of long.split(" ")) void loadPeople(id).then(people => {
      if (!gone) setMore(current => ({ of, people: { ...(current.of === of ? current.people : {}), [id]: people } }));
    }, () => undefined);
    return () => { gone = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the reader is made anew as the window draws; which people it reads is `of` and `long`
  }, [of, long]);
  return invitedAboveOf(state, more.of === of ? more.people : {});
}
