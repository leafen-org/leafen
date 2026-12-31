import { useEffect, useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SidebarActionMenu, type SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { useSidebarLayout } from "@/components/shell/AppShell";
import type { TeamspaceFromGroup } from "@/components/teamspace/TeamspaceCreatePanel";
import { canCreateNativeTeamspace } from "@/lib/nativeWorkspaceRolePolicy";
import { Copy, DotsHorizontal, Pencil, PersonCircleFillIcon, PersonKeyIcon, RoundCloseIcon, Search, Trash } from "@/icons/leafen";
import { PageIconPicker } from "@/components/page/PageIconPicker";
import { useCopyNotice } from "@/lib/copyNotice";
import { useProductToast } from "@/lib/productToast";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { ReadFailed } from "@/components/ReadFailed";
import type { Session, Workspace } from "@/types";
import type { WorkspacePermissionGroupChange, WorkspacePermissionGroupDetail } from "@/workspaceMembershipApi";
import type { WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";
import { WorkspaceGroupAddMembers } from "./WorkspaceGroupAddMembers";
import { groupMembersReaderFirst } from "./groupMemberOrder";
import { WorkspaceGroupIcon } from "./WorkspaceGroupIcon";
import { SettingsPhoneMenuScreen } from "./SettingsPhoneMenuScreen";
import styles from "./WorkspaceGroupDetail.module.css";
import memberRows from "./WorkspaceGroupMemberRows.module.css";
import nameFieldStyles from "./NameInPlaceField.module.css";
import { caretAtEnd, nameFieldKeyDown } from "./nameInPlaceField";
import { useSavedAsItGoes } from "../../../../shared-web/src/typedOver";
import phoneLines from "./WorkspaceMemberPhoneList.module.css";
import { KeptIconGlyph, keptIconPicture, keptIconUploadTarget } from "@/components/teamspace/KeptIconGlyph";
import { HoverTip } from "@/components/IconTipButton";
import { useKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import { nameInitial } from "@/lib/nameInitial";
import { SelfMark } from "@/components/people/SelfMark";
import { ownWords } from "@/lib/textDirection";
import { useWindowedRows, windowGapStyle } from "@/lib/useWindowedRows";

type GroupTab = "general" | "members" | "teamspaces";

/** Members drawn whole up to this many; past it, those near what the window shows. */
const WINDOW_THRESHOLD = 60;
/** A member's row before it is drawn: 44px and the 4px under it, a phone's 10px over, two lines and 14px under. */
const ROW_HEIGHT = 48;
const PHONE_ROW_HEIGHT = 66;

/**
 * A group opened from 설정 → 사람 → 그룹: its 64px mark — a person in a ring until
 * it has an icon — its name — the pencil of whoever keeps it (a workspace
 * owner, or the group's own, as the server says) turns it into a field kept
 * as it is left — and how many are in it, then 일반 (its ID to copy, "그룹
 * 정보로 팀스페이스 생성" and deleting it, dim for whoever doesn't keep it),
 * 멤버 (a search, "멤버 추가" and each member's "…" with "그룹에서 제거", and
 * for a workspace owner making them the group's owner or a member again) and
 * 팀스페이스 (the teamspaces it is in). "팀스페이스 생성하기" hands the group to the list,
 * which opens the new teamspace's window in this one's place
 * (onMakeTeamspace). Only the members near what the window shows are
 * drawn: a group of 10,000 drew every row as 멤버 opened (2026-12-13).
 */
export function WorkspaceGroupDetailDialog({ session, workspace, members, membersReading, groupId, canNameOwners, onClose, onChanged, onMakeTeamspace }: {
  session: Session;
  workspace: Workspace;
  members: WorkspaceMemberDirectoryItem[];
  /** Members are only the first of the workspace's, the rest being read: those of the group among them have no name yet. */
  membersReading: boolean;
  groupId: string;
  /** The reader is a workspace owner, who says who owns a group. */
  canNameOwners: boolean;
  onClose(): void;
  onChanged(): void;
  onMakeTeamspace(group: TeamspaceFromGroup): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "peopleProfiles", "common"]);
  const { phone } = useSidebarLayout(true);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const [group, setGroup] = useState<WorkspacePermissionGroupDetail | null>(null);
  // A company group is changed where the company keeps it, by no one here.
  const company = group?.source === "company";
  const canManage = group?.canManage ?? (canNameOwners && !company);
  const [tab, setTab] = useState<GroupTab>("general");
  const [naming, setNaming] = useState(false);
  const [name, setName] = useState("");
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const [menuFor, setMenuFor] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A new name refused (another group has it) is said under its field, which stays open with it to change, its look its own.
  const [nameError, setNameError] = useState("");
  const { notify } = useProductToast();
  // A failed read of the group, said where it shows with a way to read again.
  const [readFailed, setReadFailed] = useState("");
  const [readTurn, setReadTurn] = useState(0);
  const [iconPicking, setIconPicking] = useState(false);
  // Whoever may make a teamspace makes one from the group; where the
  // workspace keeps that to its owners (as the sidebar last read it), the
  // button is dim for everyone else and its tip says why.
  const keptTeamspaces = useKeptTeamspaces(session.user.id, workspace.id);
  const canMakeTeamspace = canCreateNativeTeamspace(workspace, keptTeamspaces?.ownersOnlyCreate);
  const copy = useCopyNotice();
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => leave(),
  });

  useEffect(() => {
    const controller = new AbortController();
    api.readWorkspaceGroup(session, workspace.id, groupId, controller.signal).then((detail) => {
      if (controller.signal.aborted) return;
      setGroup(detail);
      setName(detail.name);
    }, (failure) => { if (!controller.signal.aborted) setReadFailed(settingsErrorMessage(failure, t("groupLoadFailed"))); });
    return () => controller.abort();
  }, [groupId, readTurn, session, t, workspace.id]);

  const byId = useMemo(() => new Map(members.filter((member) => !member.app).map((member) => [member.userId, member])), [members]);

  // Its changes go one after another, in the order they were made. A name goes as its field is left, by a press on
  // something else of the window's or on what closes it: it holds none of them, and goes on where the window closed.
  const lane = useRef<Promise<unknown>>(Promise.resolve()), open = useRef(true);
  useEffect(() => {
    open.current = true;
    return () => { open.current = false; };
  }, []);
  function change(input: WorkspacePermissionGroupChange): Promise<boolean> {
    const naming = input.name !== undefined;
    if (!naming) {
      if (busy) return Promise.resolve(false);
      setBusy(true);
    }
    setError("");
    const sent = lane.current.then(async () => {
      try {
        const next = await api.changeWorkspaceGroup(session, workspace.id, groupId, input);
        setGroup(next);
        // Typed on since it was sent, the field keeps what it says.
        if (naming) setName((typed) => typed.trim() === input.name ? next.name : typed);
        onChanged();
        return true;
      } catch (failure) {
        const said = settingsErrorMessage(failure, t("groupUpdateFailed"));
        if (!open.current) notify(said, "error");
        else if (naming) setNameError(said);
        else setError(said);
        return false;
      }
    });
    lane.current = sent;
    return naming ? sent : sent.finally(() => setBusy(false));
  }

  async function remove() {
    if (!await confirmAction({ message: t("groupDeleteConfirm"), detail: t("groupDeleteConfirmDetail"),
      confirmLabel: t("groupDeleteRow"), danger: true })) return;
    setBusy(true);
    setError("");
    try {
      await lane.current;
      await api.deleteWorkspaceGroup(session, workspace.id, groupId);
      onChanged();
      if (open.current) onClose();
    } catch (failure) {
      const said = settingsErrorMessage(failure, t("groupUpdateFailed"));
      if (!open.current) notify(said, "error");
      setError(said);
      setBusy(false);
    }
  }

  // The name keeps on Enter, as its field is left, or as the window closes
  // with it still in hand; left empty, it is the name it was. The field stays
  // until the name is kept — Enter leaves the caret in it: one refused stays
  // in it with why under it until it is sent again, to change or leave with
  // Esc; closing the window with it says why in a notice.
  const nameAsked = useRef(""), nameNow = useRef(name);
  nameNow.current = name;
  const saveName = () => {
    const trimmed = name.trim();
    if (!group || !trimmed || trimmed === group.name) {
      setNaming(false);
      setNameError("");
      if (group) setName(group.name);
      return;
    }
    if (trimmed === nameAsked.current) return;
    nameAsked.current = trimmed;
    setNameError("");
    void change({ name: trimmed }).then((kept) => { if (kept) setNaming(nameNow.current.trim() !== trimmed); });
  };
  useSavedAsItGoes(() => { if (naming) saveName(); });
  const leave = () => {
    if (adding || iconPicking) return;
    onClose();
  };
  // The teamspace made from the group starts with its name and mark
  // (TeamspaceDialog takes them once a group). Its window takes this one's
  // place:
  // "취소" or closing it, or closing the new teamspace's window, leaves the
  // groups list.
  const makeTeamspace = () => {
    if (!group || adding || iconPicking) return;
    // A name still in its field is kept as the window goes, and the teamspace takes it.
    const typed = naming ? name.trim() : "";
    onMakeTeamspace({ id: group.id, name: typed || group.name, icon: group.icon });
  };

  const wanted = query.trim().toLowerCase();
  const shownMembers = useMemo(() => groupMembersReaderFirst(group?.members ?? [], session.user.id).map(({ userId }) => ({ userId, member: byId.get(userId) }))
    .filter(({ userId, member }) => !wanted || `${member?.displayName ?? ""} ${member?.email ?? ""} ${userId}`.toLowerCase().includes(wanted)),
  [byId, group?.members, session.user.id, wanted]);
  // Named once every member is in hand, a group's people wait for it rather than show their accounts' IDs.
  const namesReading = membersReading && (group?.members ?? []).some(({ userId }) => !byId.has(userId));
  // The row whose "…" menu is open stays drawn, the menu hanging from its button.
  const memberList = useRef<HTMLUListElement>(null);
  const menuIndex = menuFor ? shownMembers.findIndex(({ userId }) => userId === menuFor) : -1;
  const windowed = useWindowedRows({
    listRef: memberList, count: tab === "members" ? shownMembers.length : 0, threshold: WINDOW_THRESHOLD,
    estimateSize: () => phone ? PHONE_ROW_HEIGHT : ROW_HEIGHT,
    getItemKey: (index) => shownMembers[index]?.userId ?? index, pinned: menuIndex >= 0 ? [menuIndex] : [],
  });
  const shownTeamspaces = (group?.teamspaces ?? []).filter((teamspace) => !wanted || teamspace.name.toLowerCase().includes(wanted));
  const openTab = (next: GroupTab) => { setTab(next); setQuery(""); };
  // A restricted reader isn't told of everyone in the group.
  const nameOf = (userId: string) => {
    const held = byId.get(userId) ?? members.find((member) => member.userId === userId);
    return held?.displayName || held?.email || t("auditUnknownPerson");
  };
  const owners = useMemo(() => new Set((group?.members ?? []).filter((held) => held.role === "owner").map((held) => held.userId)), [group?.members]);
  // Who owns the group and leaves it can't let themselves back in, unless the workspace is theirs too.
  const removeMember = async (userId: string) => {
    if (userId === session.user.id && owners.has(userId) && !canNameOwners && !await confirmAction({
      message: t("groupLeaveOwnConfirm"), detail: t("groupLeaveOwnConfirmDetail"), confirmLabel: t("groupRemoveMember"), danger: true })) return;
    void change({ remove: [userId] });
  };
  // A workspace owner says who of the group's people owns it; a restricted member keeps none.
  const memberMenuRows = (userId: string, red: boolean): SidebarMenuRow[] => [
    ...canNameOwners && (owners.has(userId) || byId.has(userId) && !byId.get(userId)?.restricted) ? [{
      key: "owner", label: t(owners.has(userId) ? "groupOwnerDrop" : "groupOwnerMake"), icon: <PersonKeyIcon size="regular" aria-hidden="true" />,
      run: () => { setMenuFor(null); void change(owners.has(userId) ? { removeOwners: [userId] } : { addOwners: [userId] }); } }] : [],
    { key: "remove", label: t("groupRemoveMember"),
      icon: <Trash size="regular" aria-hidden="true" />, danger: red, run: () => { setMenuFor(null); void removeMember(userId); } }];

  const dialog = (
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }}>
      <Backdrop className={styles.backdrop} onClick={leave} />
      <section ref={dialogRef} className={styles.window} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || undefined} tabIndex={-1} data-group-detail-dialog={groupId}>
        <button type="button" className={styles.close} aria-label={t("common:actions.close")} onClick={leave}><RoundCloseIcon size="small" aria-hidden="true" /></button>
        {/* Its icon; the owner picks another from it. */}
        <span className={styles.markSlot}>
          {canManage && group ? (
            <button type="button" className={styles.mark} aria-label={t("groupIconChange")} disabled={busy}
              onClick={() => setIconPicking(true)} data-group-icon-button>
              <GroupWindowMark icon={group.icon} />
            </button>
          ) : <span className={styles.mark} aria-hidden="true"><GroupWindowMark icon={group?.icon} /></span>}
          {iconPicking ? (
            <PageIconPicker placement="inline" offerRandom={false} current={group?.icon} uploadTarget={keptIconUploadTarget(workspace.id, "group")}
              onPick={(emoji) => { setIconPicking(false); void change({ icon: emoji }); }}
              onPickBuiltInIcon={(value) => { setIconPicking(false); void change({ icon: value }); }}
              onPickImage={(value) => { const picture = keptIconPicture(value); if (!picture) return; setIconPicking(false); void change({ icon: picture }); }}
              onRemove={() => { setIconPicking(false); void change({ icon: "" }); }}
              onClose={() => setIconPicking(false)} />
          ) : null}
        </span>
        {naming ? (<>
          <input className={`${nameFieldStyles.field} ${styles.nameField}`} value={name} maxLength={200} autoComplete="off" autoFocus
            aria-label={t("groupCreateNameLabel")} onFocus={caretAtEnd} data-focus-leaves
            onChange={(event) => setName(event.target.value)} onBlur={saveName}
            onKeyDown={(event) => nameFieldKeyDown(event, {
              onEnter: saveName,
              onEscape: () => { setName(group?.name ?? ""); nameAsked.current = group?.name ?? ""; setNameError(""); setNaming(false); },
            })} />
          {nameError ? <p className={nameFieldStyles.reason} role="alert" data-group-name-error>{nameError}</p> : null}
        </>) : (
          <div className={styles.nameLine}>
            <h2 id={titleId}>{group?.name ?? ""}</h2>
            {canManage && group ? (
              <button type="button" className={styles.pencil} aria-label={t("groupRename")} disabled={busy} onClick={() => setNaming(true)}>
                <Pencil size="regular" aria-hidden="true" />
              </button>
            ) : null}
          </div>
        )}
        <p className={styles.count}>{group ? t("groupDetailCount", { count: group.memberCount }) : ""}</p>
        <div className={styles.tabs} role="tablist">
          {(["general", "members", "teamspaces"] as const).map((key) => (
            <button key={key} type="button" role="tab" aria-selected={tab === key} className={styles.tab} onClick={() => openTab(key)}>
              {t(key === "general" ? "groupTabGeneral" : key === "members" ? "groupTabMembers" : "groupTabTeamspaces")}
            </button>
          ))}
        </div>
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
        {readFailed && !group ? <ReadFailed message={readFailed} onRetry={() => { setReadFailed(""); setReadTurn((turn) => turn + 1); }} /> : null}
        {tab === "general" && group ? (
          <div className={styles.panel} role="tabpanel">
            <h3 className={styles.heading}>{t("groupManageTitle")}</h3>
            <div className={styles.row}>
              <span className={styles.rowText}><strong>{t("groupIdLabel")}</strong></span>
              <span className={styles.groupId}>{group.id}
                <button type="button" aria-label={t("groupIdCopy")} onClick={() => void copy(group.id, t("groupIdCopied"))}>
                  <Copy size="tiny" aria-hidden="true" /></button></span>
            </div>
            <div className={styles.row}>
              <span className={styles.rowText}><strong>{t("groupCreateTeamspaceRow")}</strong><span>{t("groupCreateTeamspaceDetail")}</span></span>
              {canMakeTeamspace ? (
                <button type="button" className={styles.secondary} disabled={busy} data-group-create-teamspace onClick={makeTeamspace}>
                  {t("groupCreateTeamspace")}
                </button>
              ) : (
                <HoverTip label={t("groupCreateTeamspaceDisabled")} width={200}>
                  <button type="button" className={styles.secondary} disabled data-group-create-teamspace>{t("groupCreateTeamspace")}</button>
                </HoverTip>
              )}
            </div>
            {company ? (
              <div className={styles.row} data-group-company>
                <span className={styles.rowText}><strong>{t("groupTypeCompany")}</strong><span>{t("groupCompanyDetail")}</span></span>
              </div>
            ) : null}
            {!company ? (
              <div className={styles.row}>
                <span className={styles.rowText}><strong>{t("groupDeleteRow")}</strong><span>{t("groupDeleteConfirmDetail")}</span></span>
                {canManage ? (
                  <button type="button" className={styles.danger} disabled={busy} data-group-delete onClick={() => void remove()}>{t("groupDeleteRow")}</button>
                ) : (
                  <HoverTip label={t("groupDeleteDisabled")} width={200}>
                    <button type="button" className={styles.danger} disabled data-group-delete>{t("groupDeleteRow")}</button>
                  </HoverTip>
                )}
              </div>
            ) : null}
          </div>
        ) : null}
        {tab !== "general" && group ? (
          <div className={styles.panel} role="tabpanel">
            <div className={styles.searchLine}>
              <label className={styles.search}>
                <Search size="small" aria-hidden="true" />
                <input value={query} autoComplete="off" onChange={(event) => setQuery(event.target.value)}
                  placeholder={t(tab === "members" ? "groupMembersSearch" : "groupTeamspacesSearch")}
                  aria-label={t(tab === "members" ? "groupMembersSearch" : "groupTeamspacesSearch")} />
              </label>
              {tab === "members" && canManage ? (
                <button type="button" className={styles.primary} disabled={busy} onClick={() => setAdding(true)}>{t("groupMembersAdd")}</button>
              ) : null}
            </div>
            {tab === "members" ? (
              namesReading ? <p className={styles.empty} role="status">{t("loadingMembers")}</p> : shownMembers.length ? (
                <ul ref={memberList} className={`${styles.list} ${memberRows.list}`} data-group-members>
                  {windowed.entries.map((entry) => {
                    if (entry.kind === "gap") return <li key={entry.key} aria-hidden="true" style={windowGapStyle(entry.size)} />;
                    const { userId, member } = shownMembers[entry.index];
                    const label = nameOf(userId);
                    return (
                      <li key={userId} ref={windowed.measure} data-index={entry.index}
                        className={phone ? `${styles.person} ${phoneLines.personLine} ${memberRows.row}` : `${styles.person} ${memberRows.row}`}
                        data-phone={phone ? "" : undefined}>
                        <PersonAvatar userId={userId} name={member?.displayName} size={28} />
                        <span className={phone ? `${styles.personText} ${phoneLines.personWords}` : styles.personText}>
                          <span className={phone ? `${styles.personName} ${phoneLines.personWordsName}` : styles.personName}>{label}
                            {userId === session.user.id ? <SelfMark /> : null}
                            {owners.has(userId) ? <span className={phone ? styles.phoneOwnerBadge : styles.ownerBadge} data-group-owner>{t("groupOwnerTag")}</span> : null}
                            {member?.restricted ? <span className={phone ? styles.phoneBadge : styles.badge}>{t("peopleProfiles:restricted")}</span> : null}</span>
                          {member?.email && member.email !== label ? <span {...ownWords("ltr")}>{member.email}</span> : null}
                        </span>
                        {canManage ? (
                          <button type="button" className={styles.more} aria-label={t("groupMemberActions", { name: label })} aria-haspopup="menu"
                            disabled={busy} onClick={(event) => { menuButton.current = event.currentTarget; setMenuFor(userId); }}>
                            <DotsHorizontal size="small" aria-hidden="true" />
                          </button>
                        ) : null}
                      </li>
                    );
                  })}
                  {windowed.after > 0 ? <li aria-hidden="true" style={windowGapStyle(windowed.after)} /> : null}
                </ul>
              ) : <p className={styles.empty}>{t(wanted ? "groupNoMatch" : "groupMembersNone")}</p>
            ) : shownTeamspaces.length ? (
              <ul className={styles.list} data-group-teamspaces>
                {shownTeamspaces.map((teamspace) => (
                  <li key={teamspace.id} className={styles.teamspace}>
                    <span className={styles.teamspaceMark} aria-hidden="true"><KeptIconGlyph icon={teamspace.icon} fallback={nameInitial(teamspace.name)} /></span>
                    <span {...ownWords()}>{teamspace.name}</span>
                  </li>
                ))}
              </ul>
            ) : <p className={styles.empty}>{t(wanted ? "groupNoMatch" : "groupTeamspacesNone")}</p>}
          </div>
        ) : null}
      </section>
      {/* A member's "…" opens right under it from its start, past the window's edge;
          on a phone, the whole screen its settings menus take (SettingsPhoneMenuScreen), its removal red. */}
      {menuFor && phone ? (
        <SettingsPhoneMenuScreen title={nameOf(menuFor)}
          label={t("groupMemberActions", { name: nameOf(menuFor) })} close={() => setMenuFor(null)}
          rows={memberMenuRows(menuFor, true)} />
      ) : menuFor ? (
        <SidebarActionMenu button={menuButton} width={248} gap={0} pastWindow
          label={t("groupMemberActions", { name: nameOf(menuFor) })} close={() => setMenuFor(null)}
          rows={memberMenuRows(menuFor, false)} />
      ) : null}
      {adding && group ? (
        <WorkspaceGroupAddMembers groupName={group.name} candidates={[...byId.values()].filter((member) => !group.members.some((held) => held.userId === member.userId))}
          reading={membersReading} busy={busy} onClose={() => setAdding(false)}
          onAdd={async (userIds) => { if (await change({ add: userIds })) setAdding(false); }} />
      ) : null}
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}

/**
 * The window's 64px mark: the group's icon, or a filled person in a ring.
 */
function GroupWindowMark({ icon }: { icon?: string }) {
  return icon ? <WorkspaceGroupIcon icon={icon} size={64} /> : <PersonCircleFillIcon pixels={64} aria-hidden="true" />;
}
