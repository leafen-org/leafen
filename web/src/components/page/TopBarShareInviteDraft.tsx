import { useEffect, useRef, useState, type MutableRefObject, type RefObject } from "react";
import type { useTranslation } from "react-i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { accessRequestErrorCodes } from "@/accessRequestWire.generated";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { principalKey, usePrincipalSearch, withPrincipalsFound } from "@/components/people/usePrincipalSearch";
import type { ProductStatusSink } from "@/lib/productStatus";
import type { useOptionalProductToast } from "@/lib/productToast";
import { accessRequestMessage } from "@/lib/accessRequestMessage";
import { publicMutationService, subjectOf } from "@/lib/publicMutationService";
import { userErrorText } from "@/lib/settingsErrors";
import {
  publicMutationErrorCodes, type PublicMutationInheritedPerson, type PublicMutationInput, type PublicMutationOtherAccess, type PublicMutationPrincipalOption,
  type PublicMutationRole, type PublicMutationState,
} from "@/publicMutationWire.generated";
import type { Session } from "@/types";
import { inviteStartRole, sharePermissionLabel } from "./TopBarSharePermissionPicker";
import type { ShareAlreadyShared } from "./TopBarShareInviteField";
import {
  finishInviteDraft, INVITE_DOMAINS, inviteAddressOptions, isInviteAddress, matchingPrincipalOptions, principalAtAddress, principalForInvite,
  principalForTypedAddress, shareDoneNotice, shareIsYou, sharesByPerson, type SelectedPrincipal, type ShareMutationOutcome,
} from "./topBarShareModel";
import { readShareLinkedClosed, shareLinkedPagesToRead } from "@/lib/shareLinkedClosed";
import { ShareLinkedClosedDialog, useShareLinkedClosedState } from "./ShareLinkedClosedDialog";
import { typedValues } from "../../../../shared-web/src/typedValues";
import { listed } from "@/lib/sentenceGap";
import { alreadyHasWords, useInvitedAbove } from "./shareInvitedAbove";
import { sharedAboveTitle } from "./TopBarShareInherited";

type Grant = Omit<PublicMutationInput, "requestId" | "expectedRevision">;

// How long a share's words follow what becomes of its invitations' mail.
const SHARE_MAIL_FOLLOW_MS = 15_000;

/**
 * The share window's invite: what is typed, the people chosen as chips, the
 * role and message they go with, and sharing with each in turn. The window
 * owns the page's sharing and every change's fence (runMutation); this owns
 * only the invite being written, which a fresh window starts empty again.
 */
export function useShareInviteDraft({ session, pageId, subject, pageTop, initialInvite, state, stateRef, setBusy, setErrorCode, runMutation, alreadyHas, loadInheritedPeople,
  onStatus, toast, phone, inputRef, t }: {
  session: Session; pageId: string; initialInvite: string;
  /** What the window shares: the page, or a database in it (databaseShareSubject). */
  subject: string;
  /** The page is known to sit under no page or database (its parent read as none; a row page's window doesn't say). */
  pageTop: boolean;
  state: PublicMutationState | null; stateRef: MutableRefObject<PublicMutationState | null>;
  setBusy(next: boolean): void; setErrorCode(next: string): void;
  runMutation(input: Grant): Promise<ShareMutationOutcome>;
  /** What the last change's one has another way, where that is as much as the share gives or more. */
  alreadyHas: { readonly current: PublicMutationOtherAccess | undefined };
  /** Everyone a row of the people from above has, past the ones it was read with. */
  loadInheritedPeople(pageAboveId: string): Promise<PublicMutationInheritedPerson[]>;
  onStatus: ProductStatusSink; toast: ReturnType<typeof useOptionalProductToast>; phone: boolean;
  inputRef: RefObject<HTMLInputElement | null>; t: ReturnType<typeof useTranslation>["t"];
}) {
  const [draft, setDraft] = useState(initialInvite);
  const [invalidInvites, setInvalidInvites] = useState<string[]>([]);
  const [message, setMessage] = useState("");
  // "공유하기" with nothing typed opens the invite step on its suggestions.
  const [opened, setOpened] = useState(false);
  const [chips, setChips] = useState<SelectedPrincipal[]>([]);
  const pending = useRef<SelectedPrincipal | null>(null);
  const refused = useRef<Promise<boolean> | null>(null);
  const [focusRequest, setFocusRequest] = useState(0);
  const [role, setRole] = useState<PublicMutationRole>(inviteStartRole);
  // Someone only an owner may let in — a guest, or a restricted member the policy wants approved —, whom the same
  // press asks the owners for instead of sharing: the refusal that says so (approval), and the ask under way, which
  // keeps that refusal's words off the window.
  const approval = useRef<{ principal: SelectedPrincipal; role: PublicMutationRole } | null>(null);
  const approvalAsked = () => approval.current;
  const [guestRequest, setGuestRequest] = useState(false);
  const focusField = () => setFocusRequest(value => value + 1);
  const [linked, setLinked] = useShareLinkedClosedState();
  // Those to invite past the ones the window read — the rest of the workspace's, and the server's people the
  // person finds, who are never suggested —, looked for by what is typed.
  const past = usePrincipalSearch({ typed: draft, partial: true,
    find: (words, signal) => publicMutationService.principalsNamed(session, subject, words, signal) });
  const offered = withPrincipalsFound(state?.principalOptions ?? [], past.people);
  const lookup = useRef<AbortController | null>(null);
  useEffect(() => () => lookup.current?.abort(), []);
  // Who is found at an address is asked once while the window stands: a chip asked as it is made has its answer when
  // it is shared with. A look that failed is asked again.
  const looks = useRef(new Map<string, ReturnType<typeof publicMutationService.principalsNamed>>());
  const atAddress = (address: string) => principalAtAddress(address, offered, words => {
    const key = `${subject} ${words}`, asked = looks.current.get(key);
    if (asked) return asked;
    const look = publicMutationService.principalsNamed(session, subject, words, (lookup.current ??= new AbortController()).signal);
    looks.current.set(key, look);
    look.catch(() => looks.current.delete(key));
    return look;
  });
  // What the last share said, followed a while as the window reads the page's sharing again: the server tries
  // an invitation's mail at once, and a try that failed after the share's answer says so in place of "보냄",
  // as the invitee's row does (2026-12-09: the toast said it went over a row saying it hadn't).
  const said = useRef<{ shared: SelectedPrincipal[]; message: string; detail?: string; until: number } | null>(null);
  useEffect(() => {
    const last = said.current;
    if (!last || !state) return;
    if (Date.now() > last.until) { said.current = null; return; }
    const now = shareDoneNotice(last.shared, state, t);
    if (now.message === last.message && now.detail === last.detail) return;
    said.current = null;
    if (toast) {
      toast.dismissMessage(last.message);
      toast.notify(now.message, "default", undefined, undefined, now.detail);
    } else onStatus(now.detail ? `${now.message}. ${now.detail}` : now.message, "default");
  }, [onStatus, state, t, toast]);

  // A share an owner must approve is asked of the owners instead (the window's runMutation tells every refusal here).
  function noteRefusal(error: unknown, input: object) {
    // A person's page refuses a restricted member: the window says so in
    // a notice answered "확인", with no line of its own, the person still
    // offered.
    if (error instanceof LeafenApiError && error.code === publicMutationErrorCodes.personPageRestricted) {
      setErrorCode("");
      refused.current = confirmAction({ message: t("topBar:inviteFailed"), confirmLabel: t("topBar:inviteFailedOk"), cancelLabel: null });
      return;
    }
    if (!(error instanceof LeafenApiError && error.code === accessRequestErrorCodes.guestInviteRequiresApproval) || !("action" in input)) return;
    const grant = input as Grant;
    if (grant.action === "grant_permission" && grant.principalType && grant.principalId && grant.role) {
      approval.current = { principal: pending.current ?? principalForInvite(grant.principalId, null), role: grant.role };
      setGuestRequest(true);
    }
  }

  // Everyone chosen and every address typed (commas between) is shared with in turn, or asked of the owners where
  // only they may let them in; the first other refusal stops the rest.
  async function submit() {
    const parts = typedValues(draft);
    // Words that are no address go nowhere: the button does nothing for them.
    if (!parts.every(isInviteAddress)) return;
    // The person sharing, chosen on a phone, has the page already: inviting them alone just closes the screen.
    // A known person's address is that person (principalAtAddress), once whoever it is typed for.
    const principals: SelectedPrincipal[] = [];
    if (parts.length || chips.some(chip => chip.principalType === "email")) setBusy(true);
    try {
      const chosen = [...chips, ...parts.map(part => principalForInvite(part, null))];
      for (const principal of await Promise.all(chosen.map(one => one.principalType === "email" ? atAddress(one.principalId) : one))) {
        if (principal.principalId && !(principal.principalType === "user" && principal.principalId === session.user.id)
          && !principals.some(other => principalKey(other) === principalKey(principal))) principals.push(principal);
      }
    } finally {
      setBusy(false);
    }
    // The window went meanwhile.
    if (lookup.current?.signal.aborted) return;
    if (!principals.length) { if (chips.length) { setChips([]); setMessage(""); setOpened(false); } return; }
    const shared: SelectedPrincipal[] = [], asked: SelectedPrincipal[] = [], kept: { label: string; has: PublicMutationOtherAccess }[] = [];
    const given: SelectedPrincipal[] = [];
    for (const principal of principals) {
      pending.current = principal;
      approval.current = null;
      const outcome = await runMutation({
        action: "grant_permission",
        principalType: principal.principalType,
        principalId: principal.principalId,
        role, inviteMessage: message,
      });
      if (outcome === "succeeded") {
        shared.push(principal);
        if (alreadyHas.current) kept.push({ label: principal.label || principal.principalId, has: alreadyHas.current });
        else given.push(principal);
        continue;
      }
      // One only an owner may let in is asked of them, the same press going on to the rest.
      const ask = approvalAsked();
      if (!ask || !await askOwners(ask.principal, ask.role)) break;
      asked.push(principal);
    }
    pending.current = null;
    // The field takes the keys again once a refusal's notice is answered.
    const notice = refused.current;
    refused.current = null;
    if (notice) await notice;
    if (asked.length) onStatus(t("topBar:guestInviteRequested", { name: listed(asked.map(({ label, principalId }) => label || principalId)) }), "default");
    if (shared.length) {
      void askLinkedClosed(shared);
    }
    // The share gave these nothing they didn't have: that is said, not that it was shared with them.
    const keptWords = alreadyHasWords(kept, t);
    if (!given.length && keptWords) onStatus(keptWords, "default");
    if (given.length) {
      // An invitation whose mail didn't go, or went without its link, says so under it (shareDoneNotice).
      const notice = shareDoneNotice(given, stateRef.current, t), detail = [notice.detail, keptWords].filter(Boolean).join(" ");
      if (detail && toast) toast.notify(notice.message, "default", undefined, undefined, detail);
      else onStatus(detail ? `${notice.message}. ${detail}` : notice.message, "default");
      said.current = { shared: given, message: notice.message, detail: notice.detail, until: Date.now() + SHARE_MAIL_FOLLOW_MS };
    }
    if (shared.length || asked.length) {
      const left = principals.slice(shared.length + asked.length);
      setChips(left);
      setDraft("");
      setInvalidInvites([]);
      if (!left.length) { setMessage(""); setOpened(false); }
    }
    if (inputRef.current?.isConnected) focusField();
  }

  // Once shared, the pages the page links to that those people still can't open, and the sharer may share,
  // are offered to open to them to read (ShareLinkedClosedDialog); a read that fails is tried once more, and
  // then says it couldn't check, the share itself done.
  async function askLinkedClosed(shared: readonly SelectedPrincipal[]) {
    const principals = shared.map(({ principalType, principalId }) => ({ principalType, principalId }));
    const read = () => readShareLinkedClosed(session, pageId, principals);
    const pages = await read().catch(read).catch(() => null);
    if (!pages) { onStatus(t("topBar:linkedClosed.unread"), "error"); return; }
    if (pages.length) setLinked({ names: listed(shared.map(({ label, principalId }) => label || principalId)), pages, principals, busy: false });
  }

  // Once they may read every page, a toast says so.
  async function allowLinked() {
    if (!linked || linked.busy) return;
    setLinked({ ...linked, busy: true });
    const refusedShares = await shareLinkedPagesToRead(session, linked.pages, linked.principals);
    setLinked(null);
    onStatus(t(refusedShares ? "topBar:linkedClosed.refused" : "topBar:linkedClosed.allowed"), refusedShares ? "error" : "default");
  }

  // Words an input method is still composing only show: a "、" among them finishes nothing until they are done.
  function changeDraft(next: string, composing: boolean) {
    const { typing, addresses, invalid, finished } = finishInviteDraft(next);
    if (composing || !finished) { setDraft(next); return; }
    const added = addresses.map(address => principalForTypedAddress(address, offered));
    setChips(current => [...current, ...added.filter(principal => !current.some(chip => principalKey(chip) === principalKey(principal)))]);
    void settle(added);
    setInvalidInvites(current => [...current, ...invalid]);
    setDraft(typing);
    setOpened(true);
  }

  // A chip of an address someone here is found at becomes that person's.
  async function settle(added: readonly SelectedPrincipal[]) {
    await Promise.all(added.map(async chip => {
      if (chip.principalType !== "email") return;
      const person = await atAddress(chip.principalId);
      if (person.principalType !== "user" || lookup.current?.signal.aborted) return;
      setChips(current => current.some(other => principalKey(other) === principalKey(person))
        ? current.filter(other => other !== chip) : current.map(other => other === chip ? person : other));
    }));
  }

  function toggleChip(option: PublicMutationPrincipalOption) {
    const key = `${option.principalType}:${option.principalId}`;
    if (option.principalType === "email" && !isInviteAddress(option.principalId)) {
      setInvalidInvites(current => [...current, option.principalId]);
      setDraft("");
      setOpened(true);
      return;
    }
    const picked: SelectedPrincipal = { label: option.label, principalType: option.principalType, principalId: option.principalId, guest: option.guest, restricted: option.restricted };
    setChips(current => current.some(chip => `${chip.principalType}:${chip.principalId}` === key)
      ? current.filter(chip => `${chip.principalType}:${chip.principalId}` !== key) : [...current, picked]);
    void settle([picked]);
    setDraft("");
  }

  // Asks the owners to let someone in, the share's refusal words kept off the window while it goes; a request that
  // fails says so in their place, and the press stops there.
  async function askOwners(principal: SelectedPrincipal, requested: PublicMutationRole) {
    if (principal.principalType !== "user" && principal.principalType !== "email") { setGuestRequest(false); return false; }
    setBusy(true);
    // A database's own window asks for that database alone, as it shares it.
    const { database } = subjectOf(subject);
    try {
      await api.requestGuestInvite(session, pageId, {
        principalType: principal.principalType, principalId: principal.principalId, role: requested,
        // The note goes to them with the share once an owner approves it.
        ...(message.trim() ? { message: accessRequestMessage(message) } : {}),
        ...(database ? { databaseId: database } : {}),
      });
      setErrorCode("");
      return true;
    } catch (error: unknown) {
      setErrorCode(userErrorText(error, t("topBar:guestInviteRequestFailed")));
      return false;
    } finally {
      setBusy(false);
      setGuestRequest(false);
    }
  }

  const inviting = state?.canManage !== false && Boolean(opened || draft.trim() || chips.length || message.trim());
  // Who the page isn't shared with yet. A computer never offers the person sharing; a phone's "사용자 선택"
  // leads with them unless the page is shared with them on itself: on a page under
  // one of theirs they lead, on a page whose sharing is set on it — unlinked from its parent's,
  // or after inviting themselves — they are not offered. A private page's owner
  // holds theirs on it at the top of their pages (a private page carries its maker's own share) and on a
  // page unlinked from its parent's; under it they hold it from above.
  const holder = state?.accessOwner;
  const holdsHere = Boolean(holder?.privatePage && (pageTop || state?.shareUnlink));
  const holderOut = holder && (holder.principalId !== session.user.id || holdsHere) ? holder.principalId : "";
  // Someone from the person's other workspaces comes in as a guest from outside: not offered where those are kept out.
  const outsideKept = state?.guestsAllowed === false || state?.externalEmailAllowed === false;
  // Whom a page above, or the teamspace's own, gives the page has it already: found, they are listed so with their role.
  const above = useInvitedAbove(state, Boolean(draft.trim()), loadInheritedPeople);
  const suggestions = matchingPrincipalOptions(offered.filter(option => !(outsideKept && option.colleague && option.guest)),
    [...state?.permissions ?? [], ...above.map(({ person }) => ({ principalType: person.principalType, principalId: person.principalId, principalUserId: person.userId }))], draft,
    phone ? [holderOut] : [session.user.id, holder?.principalId ?? ""], phone ? session.user.id : "", past.holds);
  const query = draft.trim().toLocaleLowerCase();
  // The full access row's person once, as the access list draws them (TopBarShareAccessPanel), where someone holds it.
  const holderId = state?.accessOwner.principalId ?? "";
  const alreadyShared: ShareAlreadyShared[] = !query || !state ? [] : [
    ...(holderId ? [{ key: `owner:${holderId}`, label: state.accessOwner.label, email: state.accessOwner.email,
      roleLabel: t("topBar:fullAccess"), isYou: state.accessOwner.isCurrent, userId: holderId }] : []),
    ...sharesByPerson(state.permissions).filter(permission => !holderId
      || (permission.principalUserId || (permission.principalType === "user" ? permission.principalId : "")) !== holderId).map(permission => ({
      key: permission.id, label: permission.principalLabel, email: permission.principalEmail,
      roleLabel: sharePermissionLabel(permission.role, t),
      isYou: shareIsYou(permission, session.user),
      // An address someone joined by is that person, with their face, as the access list's row (principalUserId).
      userId: permission.principalUserId || (permission.principalType === "user" ? permission.principalId : undefined),
      guest: permission.guest, restricted: permission.restricted,
    })),
    ...above.filter(({ person }) => !holderId || (person.userId || person.principalId) !== holderId).map(({ group, person }) => ({
      key: `above:${group.pageId}:${person.principalType}:${person.principalId}`, label: person.label, email: person.email,
      roleLabel: sharePermissionLabel(person.role, t), isYou: (person.userId || person.principalId) === session.user.id,
      userId: person.userId || (person.principalType === "user" ? person.principalId : undefined),
      guest: person.guest, restricted: person.restricted, above: { group, person }, from: t("topBar:inheritedGroup", { title: sharedAboveTitle(group, person) }),
    })),
  ].filter(row => `${row.label} ${row.email}`.toLocaleLowerCase().includes(query));
  // Words that match no one, and no one here already, offer addresses, unless addresses can't be invited at all —
  // once the server has looked past those read (usePrincipalSearch). A whole address is offered at once, Enter right
  // after it choosing it; whoever is found at it takes its row, or its chip (settle).
  const addressOptions = past.waiting && !isInviteAddress(draft.trim()) || suggestions.length || alreadyShared.length || state?.guestsAllowed === false || state?.externalEmailAllowed === false
    ? [] : inviteAddressOptions(draft, phone ? [] : INVITE_DOMAINS);

  return {
    inviting, guestRequest, noteRefusal, focusField,
    /** Chosen people, a message or a refused address: closing asks before dropping them. */
    unsent: Boolean(chips.length || message.trim() || invalidInvites.length),
    /** The invite's part of the share tab (TopBarShareAccessPanel). */
    panel: {
      focusRequest, inputRef, draft, onDraft: changeDraft, addressRows: addressOptions.length > 0, invalidInvites,
      chips, onRemoveChip: (chip: SelectedPrincipal) => { setOpened(true); setChips(current => current.filter(item => item !== chip)); },
      candidates: addressOptions.length ? addressOptions : suggestions, onToggle: toggleChip, alreadyShared, inviting,
      peopleSearch: past.search, searchingPeople: past.waiting,
      onBack: () => { setOpened(false); setDraft(""); setInvalidInvites([]); setChips([]); setMessage(""); focusField(); },
      onOpenInvite: () => { setOpened(true); focusField(); },
      role, onRole: setRole, message, onMessage: setMessage,
      onInvite: () => void submit(),
    },
    /** The question after a share whose linked pages some of them can't open. */
    linkedClosed: linked ? <ShareLinkedClosedDialog names={linked.names} pages={linked.pages} busy={linked.busy}
      onAllow={() => void allowLinked()} onClose={() => { if (!linked.busy) setLinked(null); }} /> : null,
  };
}
