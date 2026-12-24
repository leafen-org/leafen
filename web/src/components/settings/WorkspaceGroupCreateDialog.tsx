import { type FormEvent, useId, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { MakeOnce } from "@/lib/uncertainWrites";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { GroupPeopleIcon, X } from "@/icons/leafen";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { AnchoredIconPicker, type IconPickerAnchor } from "@/components/page/AnchoredEmojiPicker";
import { WorkspaceGroupIcon } from "./WorkspaceGroupIcon";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { settingsErrorMessage, writeUncertainMark } from "@/lib/settingsErrors";
import type { Session, Workspace } from "@/types";
import type { WorkspacePermissionGroup } from "@/workspaceMembershipApi";
import type { WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";
import groupStyles from "./WorkspaceGroupCreate.module.css";
import { keptIconPicture, keptIconUploadTarget } from "@/components/teamspace/KeptIconGlyph";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { shownInSight } from "@/lib/shownInSight";
import { ownWords } from "@/lib/textDirection";

/**
 * "새 그룹 생성": a group icon over the title and a line on what
 * groups do, the group's icon — an emoji picked from the box before the name,
 * the people mark until one is — and name,
 * its members picked from the workspace's ("아직 멤버 없음" until one is), a
 * full-width "그룹 생성" that waits for a name, and "취소" under it. It opens
 * on the members field. The group made goes to
 * `onCreated`, which opens its window.
 */
export function WorkspaceGroupCreateDialog({ session, workspace, members, membersReading, make, onClose, onCreated }: {
  session: Session;
  workspace: Workspace;
  members: WorkspaceMemberDirectoryItem[];
  /** Members are only the first of them, the rest being read: a name not found yet isn't said to be no one's. */
  membersReading: boolean;
  /** Runs the make so one sent without the answer isn't made twice. */
  make: MakeOnce;
  onClose(): void;
  onCreated(group: WorkspacePermissionGroup): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const nameId = useId();
  const membersId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const membersRef = useRef<HTMLInputElement>(null);
  const [name, setName] = useState("");
  const [icon, setIcon] = useState("");
  // The picker lies over the window, which scrolls on a low screen, not in it.
  const [iconAnchor, setIconAnchor] = useState<IconPickerAnchor | null>(null);
  const [query, setQuery] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useAttemptNotice<string>(name, picked);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy && !iconAnchor) onClose(); },
    initialFocus: membersRef,
  });
  const people = members.filter((member) => !member.app);
  const byId = new Map(people.map((member) => [member.userId, member]));
  const normalized = query.trim().toLowerCase();
  const choices = normalized
    ? people.filter((member) => !picked.includes(member.userId)
      && `${member.displayName} ${member.email}`.toLowerCase().includes(normalized)).slice(0, 8)
    : [];

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!name.trim() || busy) return;
    setBusy(true);
    setError("");
    try {
      onCreated(await make(() => api.createWorkspaceGroup(session, workspace.id, { name: name.trim(), icon, memberIds: picked })));
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("groupCreateFailed")));
      setBusy(false);
    }
  }

  const dialog = (
    <div ref={overlayRef} className={groupStyles.overlay} style={{ zIndex }}>
      <Backdrop className={groupStyles.backdrop}
        disabled={busy} onClick={() => { if (!busy) onClose(); }} />
      <section ref={dialogRef} className={`${groupStyles.dialog} ${groupStyles.createDialog}`} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || undefined} tabIndex={-1} data-group-create-dialog>
        <form className={groupStyles.dialogForm} onSubmit={submit}>
          <div className={groupStyles.head}>
            <GroupPeopleIcon size="large" aria-hidden="true" />
            <h2 id={titleId}>{t("groupCreateTitle")}</h2>
            <p className={groupStyles.dialogLead}>{t("groupCreateLead")}</p>
          </div>
          <label htmlFor={nameId}>{t("groupCreateIconAndName")}</label>
          <span className={groupStyles.nameRow}>
            <span className={groupStyles.iconSlot}>
              <button type="button" className={groupStyles.nameIcon} aria-label={t("groupIconChange")} disabled={busy}
                onClick={(event) => setIconAnchor(event.currentTarget.getBoundingClientRect())} data-group-create-icon>
                {/* The box holds its two people at 24px, a picked emoji at 20. */}
                <WorkspaceGroupIcon icon={icon} size={icon ? 20 : 24} />
              </button>
              {iconAnchor ? (
                <ErrorBoundary scope="group-icon-picker">
                  <AnchoredIconPicker anchor={iconAnchor} gap={2} onClose={() => setIconAnchor(null)} picker={{
                    offerRandom: false, current: icon, uploadTarget: keptIconUploadTarget(workspace.id, "group"),
                    onPick: (emoji) => { setIconAnchor(null); setIcon(emoji); },
                    onPickBuiltInIcon: (value) => { setIconAnchor(null); setIcon(value); },
                    onPickImage: (value) => { const picture = keptIconPicture(value); if (!picture) return; setIconAnchor(null); setIcon(picture); },
                    onRemove: () => { setIconAnchor(null); setIcon(""); },
                  }} />
                </ErrorBoundary>
              ) : null}
            </span>
            <input id={nameId} value={name} maxLength={200} placeholder={t("groupCreateNamePlaceholder")}
              autoComplete="off" onChange={(event) => setName(event.target.value)} />
          </span>
          <label htmlFor={membersId}>{t("groupCreateMembersLabel")}</label>
          <div className={groupStyles.memberField}>
            {picked.map((userId) => {
              const member = byId.get(userId);
              return (
                <span key={userId} className={groupStyles.chip}>
                  {member?.displayName || member?.email || userId}
                  <button type="button" aria-label={t("groupCreateRemoveMember", { name: member?.displayName || member?.email || userId })}
                    onClick={() => setPicked((current) => current.filter((id) => id !== userId))}>
                    <X size="tiny" aria-hidden="true" />
                  </button>
                </span>
              );
            })}
            <input ref={membersRef} id={membersId} value={query} autoComplete="off"
              placeholder={picked.length ? "" : t("groupCreateMembersPlaceholder")}
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => {
                if (fieldEnter(event) && choices[0]) {
                  event.preventDefault();
                  setPicked((current) => [...current, choices[0].userId]);
                  setQuery("");
                } else if (event.key === "Backspace" && !query && picked.length) {
                  setPicked((current) => current.slice(0, -1));
                }
              }} />
          </div>
          {choices.length ? (
            <ul ref={shownInSight} className={groupStyles.choices} role="listbox" aria-label={t("groupCreateMembersLabel")}>
              {choices.map((member) => (
                <li key={member.userId} role="option" aria-selected="false">
                  <button type="button" onClick={() => {
                    // Picked by pointer, the focus rests on no control:
                    // not on the "그룹 생성"
                    // that stands where the list was, which Enter would press.
                    dialogRef.current?.focus({ preventScroll: true });
                    setPicked((current) => [...current, member.userId]); setQuery("");
                  }}>
                    <PersonAvatar userId={member.userId} name={member.displayName} size={20} />
                    <span {...ownWords()}>{member.displayName}</span>
                    <span className={groupStyles.choiceEmail}>{member.email}</span>
                  </button>
                </li>
              ))}
            </ul>
          ) : normalized && membersReading ? <p className={groupStyles.reading} role="status">{t("loadingMembers")}</p> : null}
          <div className={groupStyles.foot}>
            <button type="submit" className={groupStyles.create} disabled={!name.trim() || busy}>{t("groupCreate")}</button>
            {/* Why it wasn't made — a name another group has among them — under the button, the window left open. */}
            {error ? <p className={groupStyles.error} role="alert" {...writeUncertainMark(error)}>{error}</p> : null}
            <button type="button" className={groupStyles.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          </div>
        </form>
      </section>
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
