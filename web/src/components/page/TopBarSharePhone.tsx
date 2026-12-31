import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PeopleSearchFailed, type PeopleSearch } from "@/components/people/PeopleSearchFailed";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetHeadButton, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { OfflineInWindow } from "@/components/shell/OfflineInWindow";
import { CheckIcon, ChevronRight, EnvelopeLetterIcon, LinkIcon, Search } from "@/icons/leafen";
import { QuestionCircleIcon } from "@/icons/leafen/automationIcons";
import { SheetWindowContext } from "@/components/shell/sheetWindow";
import { phoneScreen } from "@/lib/screenKind";
import { InvalidInviteNote, type ShareAlreadyShared } from "./TopBarShareInviteField";
import { INVITE_GUIDE } from "./TopBarShareHead";
import { askDiscardInvite } from "./shareDiscardQuestion";
import type { PublicMutationPrincipalOption, PublicMutationRole } from "@/publicMutationWire.generated";
import { PAGE_SHARE_ROLES, sharePermissionDescription, sharePermissionLabel, type ShareRoleChoice } from "./TopBarSharePermissionPicker";
import { isInviteAddress, type SelectedPrincipal } from "./topBarShareModel";
import css from "./TopBarSharePhone.module.css";
import inviteCss from "./TopBarSharePhoneInvite.module.css";
import { SharePersonMark } from "./SharePersonMark";
import { SelfMark } from "@/components/people/SelfMark";
import { TouchInviteField } from "@/components/people/TouchInviteField";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { nameInitial } from "@/lib/nameInitial";
import { ownWords } from "@/lib/textDirection";
import { pasteAsValues, takesValues } from "../../../../shared-web/src/typedValues";

// A phone's share sheet, "공유 설정": a field that opens the invite screen,
// the people with their role under their name and "⋯", and the rest under a
// line (TopBarShareAccessPanel).

export const sharePhoneStyles = css;

const keyOf = (item: { principalType: string; principalId: string }) => `${item.principalType}:${item.principalId}`;

/**
 * The share sheet's body, its tabs and all, while the server can be reached;
 * while it can't, a state under the head saying sharing and publishing wait
 * for it (OfflineInWindow), the tabs back as
 * they were once it answers, when `onBack` reads the sharing again.
 */
export function SharePhoneOffline({ onBack, children }: { onBack(): void; children: ReactNode }) {
  const { t } = useTranslation("topBar");
  return <OfflineInWindow look="state" title={t("shareOffline.title")} body={t("shareOffline.body")} onBack={onBack}>{children}</OfflineInWindow>;
}

/** The grey field that opens the invite screen. */
export function SharePhoneSearch({ disabled, onOpen }: { disabled: boolean; onOpen(): void }) {
  const { t } = useTranslation("topBar");
  return <button type="button" className={css.search} disabled={disabled} data-share-phone-search onClick={onOpen}>
    <Search size="page" aria-hidden="true" /><span>{t("phoneInviteSearch")}</span>
  </button>;
}

/** A person's name with "(나)" and a guest's mark, and their role under it. */
export function SharePhonePersonText({ name, you, guest, role }: { name: string; you: boolean; guest?: ReactNode; role: ReactNode }) {
  const { t } = useTranslation("topBar");
  return <span className={css.personText}>
    <span className={css.personName}><span>{name}{you ? <SelfMark text={t("youMark")} /> : null}</span>{guest}</span>
    <span className={css.personRole}>{role}</span>
  </span>;
}

/** A person's row: their face, name and role, and what it ends with (its "⋯"). */
export function SharePhonePerson({ face, children, data }: { face: ReactNode; children: ReactNode; data?: Record<`data-${string}`, string | undefined> }) {
  return <div className={css.person} data-share-row {...data}>{face}{children}</div>;
}

/**
 * The row of those someone or something above gives the page to, a person's
 * row: its mark in a 40px circle, its name and "›", and under it how many
 * with their role; pressed, it opens to them.
 */
export function SharePhoneGroupRow({ icon, name, count, role, expanded, onPress, data }: {
  icon: ReactNode; name: string; count: string; role: string; expanded: boolean; onPress(): void; data: Record<`data-${string}`, string>;
}) {
  return <button type="button" className={`${css.person} ${css.group}`} aria-expanded={expanded} onClick={onPress} data-share-row {...data}>
    <SharePhoneGroupMark>{icon}</SharePhoneGroupMark>
    <span className={css.personText}>
      <span className={css.personName}><span>{name}</span><ChevronRight size="small" aria-hidden="true" /></span>
      <span className={css.personRole}>{count} · {role}</span>
    </span>
  </button>;
}

/** A group's mark where a person's face stands: in a 40px circle of the general access tile's tint. */
export function SharePhoneGroupMark({ children }: { children: ReactNode }) {
  return <span className={`${css.avatar} ${css.groupMark}`} aria-hidden="true">{children}</span>;
}

/**
 * The invite screen: "취소" and
 * "초대" at its head; the field, the people chosen as chips in it; "사용 권한
 * 수준" with the role, its choices in a sheet over it; then "사용자 선택",
 * who it isn't shared with yet — the person inviting first as "〈이름〉(나)"
 * where theirs comes from above (useShareInviteDraft) — each chosen one
 * leaving the list for the field.
 * A workspace owner's, a guest's or a restricted member's tag ends their row.
 * Its lists are the computer's field's (useShareInviteDraft): those it is
 * shared with already whose names match, under "이미 공유한 대상" with their
 * role; the people found, or words that match no one asking for an address
 * over them as a row of their own; and, for a name with no address, Leafen's own row making a guest
 * invite link, as on the computer. "ⓘ" help ends it, a row after a gap,
 * opening the guide's chapter on
 * inviting. On a touch screen wider than a phone it is the window in the
 * middle (PhoneSheetWindow) over the share sheet, its rows the window's.
 * Leaving with someone chosen or typed asks first.
 */
export function SharePhoneInvite({ query, onQuery, chips, onRemoveChip, candidates, onToggle, addressRows, invalidInvites, alreadyShared, onGuestLink,
  role, roles: offered = PAGE_SHARE_ROLES, onRole, disabled, busy, peopleSearch, selfId, onSubmit, onCancel }: {
  query: string; onQuery(next: string, composing: boolean): void; chips: SelectedPrincipal[]; onRemoveChip(chip: SelectedPrincipal): void;
  candidates: PublicMutationPrincipalOption[]; onToggle(option: PublicMutationPrincipalOption): void;
  addressRows: boolean; invalidInvites: string[]; alreadyShared: ShareAlreadyShared[];
  /** Makes a guest invite link for one with no address, where the page may have guests (TopBarShareAccessPanel). */
  onGuestLink?: () => void;
  role: PublicMutationRole; onRole(next: PublicMutationRole): void; disabled: boolean; busy: boolean; peopleSearch: PeopleSearch;
  /** The roles it offers, as the computer's field does (TopBarShareInviteField). */
  roles?: ShareRoleChoice[];
  selfId: string; onSubmit(): void; onCancel(): void;
}) {
  const { t } = useTranslation(["topBar", "common"]);
  const input = useRef<HTMLInputElement>(null);
  const [roles, setRoles] = useState(false);
  // The field takes the keys as the screen opens, a frame after the tap: on Android's Chrome the keyboard
  // comes up at once and a letter typed goes into the field; iPhone Safari keeps the keyboard down until the
  // field is tapped, as iOS does for a focus outside a tap.
  // A touch screen's focus comes a frame on as before, nothing held (focusOpenedField, loaded apart: the
  // top bar is on the first screen's path, the caret's rules with the editor).
  useEffect(() => {
    let stop: (() => void) | null = null, gone = false;
    void import("@/components/editor/openedFieldCaret").then(({ focusOpenedField }) => {
      if (!gone) stop = focusOpenedField(() => input.current, { scroll: false });
    });
    return () => { gone = true; stop?.(); };
  }, []);
  const chosen = new Set(chips.map(keyOf));
  // Only people chosen ask before leaving; words typed alone go.
  const cancel = () => {
    if (!chips.length) { onCancel(); return; }
    void askDiscardInvite(t).then(discard => { if (discard) onCancel(); else input.current?.focus(); });
  };
  const listed = candidates.filter(option => !chosen.has(keyOf(option)));
  // Words that aren't an address yet ask for one over what was typed; a whole address is offered under
  // "사용자 선택".
  const askAddress = addressRows && !isInviteAddress(query.trim());
  // A name with no "@" that matched no one yet, or only an address, is offered a guest invite link, as on the computer.
  const guestLink = onGuestLink && query.trim() && !query.includes("@") && (addressRows || !candidates.length);
  const wide = !phoneScreen();
  return <SheetWindowContext.Provider value={wide}><PhoneSheet size="screen" headEven title={t("topBar:invitePeople")} onClose={cancel}
    start={<PhoneSheetHeadButton label={t("common:actions.cancel")} onPress={cancel} />}
    action={{ label: t("topBar:inviteSend"), onPress: onSubmit, disabled: disabled || busy || (!query.trim() && !chips.length) }}
    data={{ "data-share-invite-step": "", "data-share-phone-invite": "" }}>
    <div className={inviteCss.screen} data-window={wide ? "true" : undefined}>
      <TouchInviteField inputRef={input} disabled={disabled} chipData="data-share-invite-chip"
        chips={chips.map(chip => ({ key: keyOf(chip), label: chip.label, removeLabel: t("topBar:removeInviteChip", { name: chip.label }),
          onRemove: () => onRemoveChip(chip) }))}>
        {/* An email field: the
            email keyboard, small letters with "@", "." and ".com" (iPhone Safari's with "@" and "."). */}
        <input ref={input} type="email" value={query} placeholder={chips.length ? "" : t("topBar:phoneInvitePlaceholder")} disabled={disabled}
          autoComplete="off"
          aria-label={t("topBar:invitePeople")} {...takesValues(next => onQuery(next, false), next => onQuery(next, true))} onPaste={pasteAsValues}
          onKeyDown={event => {
            if (event.key === "Backspace" && !query && chips.length) { event.preventDefault(); onRemoveChip(chips[chips.length - 1]); }
            if (fieldEnter(event)) { event.preventDefault(); onSubmit(); }
          }} />
      </TouchInviteField>
      <InvalidInviteNote names={invalidInvites} />
      <p className={inviteCss.screenLabel}>{t("topBar:inviteAccessLevel")}</p>
      <button type="button" className={inviteCss.screenRow} disabled={disabled} data-share-invite-role={role} onClick={() => setRoles(true)}>
        <span className={inviteCss.screenLabelText}>{sharePermissionLabel(role, t)}</span>
        <ChevronRight className={inviteCss.screenMore} size="small" aria-hidden="true" />
      </button>
      {alreadyShared.length ? <>
        <p className={inviteCss.screenLabel}>{t("topBar:alreadyShared")}</p>
        {alreadyShared.map(row => <div key={row.key} className={inviteCss.screenRow} data-person="" data-share-already-shared>
          {row.userId ? <PersonAvatar className={inviteCss.screenAvatar} userId={row.userId} name={row.label} size={28} />
            : <span className={inviteCss.screenAvatar} aria-hidden="true">{nameInitial(row.label)}</span>}
          <span className={inviteCss.screenLabelText} {...ownWords()}>{row.label}
            {row.isYou ? <SelfMark className={inviteCss.screenYou} text={t("topBar:youMark")} /> : null}
            {row.from ? <small className={inviteCss.screenFrom} {...ownWords()} data-share-from-above>{row.from}</small> : null}</span>
          <SharePersonMark guest={row.guest} restricted={row.restricted} />
          <span className={inviteCss.screenRole}>{row.roleLabel}</span>
        </div>)}
      </> : null}
      {listed.length ? <>
        <p className={inviteCss.screenLabel}>{t(askAddress ? "topBar:inviteTypeEmail" : "topBar:invitePick")}</p>
        {listed.map(option => <button key={keyOf(option)} type="button" className={inviteCss.screenRow} data-person="" disabled={disabled}
          data-share-principal-option={option.principalType} onClick={() => onToggle(option)}>
          {/* What was typed, after a letter. */}
          {addressRows ? <EnvelopeLetterIcon size="regular" aria-hidden="true" /> : option.principalType === "user"
            ? <PersonAvatar className={inviteCss.screenAvatar} userId={option.principalId} name={option.label} size={28} />
            : <span className={inviteCss.screenAvatar} aria-hidden="true">{nameInitial(option.label)}</span>}
          <span className={inviteCss.screenLabelText} {...ownWords()}>{option.label}
            {option.principalType === "user" && option.principalId === selfId ? <SelfMark className={inviteCss.screenYou} text={t("topBar:youMark")} /> : null}</span>
          <SharePersonMark owner={option.workspaceOwner} guest={option.guest} restricted={option.restricted} />
        </button>)}
      </> : null}
      <PeopleSearchFailed search={peopleSearch} />
      {guestLink ? <>
        <p className={inviteCss.screenLabel}>{t("topBar:inviteNoAddress")}</p>
        <button type="button" className={inviteCss.screenRow} data-person="" data-share-guest-link-offer disabled={disabled} onClick={onGuestLink}>
          <LinkIcon size="regular" aria-hidden="true" /><span className={inviteCss.screenLabelText}>{t("topBar:guestLinkNew")}</span>
        </button>
      </> : null}
      <a className={`${inviteCss.screenRow} ${inviteCss.screenHelp}`} data-person="" href={INVITE_GUIDE} target="_blank" rel="noopener noreferrer"
        data-share-invite-help="">
        <QuestionCircleIcon size="regular" aria-hidden="true" /><span className={inviteCss.screenLabelText}>{t("topBar:shareHelp")}</span>
      </a>
    </div>
    {/* Its row names the level, its sheet changes it: "사용 권한 변경" as the people's and the web link's sheets. */}
    {roles ? <PhoneSheet size="half" headEven closeButton title={t("topBar:changeAccess")} onClose={() => setRoles(false)}
      data={{ "data-share-invite-roles": "" }}>
      <PhoneSheetGroup>
        {offered.map(choice =>
          <PhoneSheetRow key={choice} label={sharePermissionLabel(choice, t)} description={sharePermissionDescription(choice, t) || undefined} more={false}
            value={role === choice ? <CheckIcon size="small" aria-hidden="true" /> : undefined}
            data={{ "data-share-role": choice, "data-checked": role === choice ? "true" : undefined }}
            onPress={() => { setRoles(false); if (choice !== "none") onRole(choice); }} />)}
      </PhoneSheetGroup>
    </PhoneSheet> : null}
  </PhoneSheet></SheetWindowContext.Provider>;
}
