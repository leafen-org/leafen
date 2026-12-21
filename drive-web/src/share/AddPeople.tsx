// The window's page for adding people and groups: who, with what role, and
// the words mailed to them. Adding to a shared drive offers the drive's five
// roles. Sharing outside the organization is asked about first, where its
// settings warn of it. Whether an address with no account here gets its
// invitation by mail is said as this server is (serverReach.tsx): where it
// doesn't, those invited are told to whoever shared, to hand their links on.
import { useRef, useState } from "react";
import { api, ApiError, type Asking, type DriveFile } from "../api";
import { saidOf } from "../refusals";
import { t } from "../i18n";
import { Icon } from "../icons";
import { FileChip, useOrganization } from "./GeneralAccess";
import { Check, Confirm, MessageField, PickButton, ShareWindow, type Pick } from "./parts";
import { keyOf, PeopleField, settled, type Chip } from "./PeopleField";
import { ExpiryButton, inThirtyDays, writtenEnd } from "./Expiry";
import { driveRoleHint, driveRoles, roleName, roles, rolesNote, type Role } from "./roles";
import { invitedHint, useInvitationMail } from "./serverReach";
import { isFolder, permissionFor } from "./sharing";
import { editorKind, kinds } from "../files/editors";

/** A Word, Excel or PowerPoint file keeps its comments and suggestions in it, so its viewers read them too: the original says so as one is added a viewer. */
const holdsComments = (file: DriveFile) => {
  const kind = editorKind(file.mimeType);
  return kind !== null && kinds[kind].pack === "office";
};

export function AddPeople({ files, title, first, members = false, as = {}, onBack, onSettings, onCopy, onShared }: {
  files: DriveFile[]; title: string; first: Chip[]; /** Added to a shared drive itself, its top folder given. */ members?: boolean; as?: Asking;
  onBack: () => void; onSettings?: () => void; onCopy?: () => void;
  /** Done; `unmailed`: the addresses invited whose invitations went by no mail, whose links are the sharer's to hand on. */
  onShared: (unmailed: string[]) => void;
}) {
  const [chips, setChips] = useState(first);
  const [role, setRole] = useState<Role>(members ? "fileOrganizer" : "writer");
  const [notify, setNotify] = useState(true);
  // An end given to the access being added, as the original's role menu adds it: a line under the field.
  const [ends, setEnds] = useState("");
  const pencil = useRef<HTMLButtonElement | null>(null);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [outside, setOutside] = useState<string | null>(null);
  const [sensitive, setSensitive] = useState(false);
  const [stopped, setStopped] = useState("");
  const organization = useOrganization();
  const mail = useInvitationMail();
  const inDrive = files.every((file) => file.driveId);
  // The person and file pairs shared already, as the role picked: sharing
  // again — after a warning, past a stop, or for the rest — goes to the
  // others only.
  const done = useRef(new Set<string>());

  /** Shares with each, those the drive doesn't know first: a question about one of them comes before anything is shared. */
  const share = async (asked = false) => {
    if (!chips.length || busy) return;
    setBusy(true);
    setError("");
    setOutside(null);
    const left: Chip[] = [];
    let why: unknown;
    // One just typed may not have been looked up yet.
    const all = await Promise.all(chips.map((chip) => settled(chip).catch(() => chip)));
    setChips(all);
    for (const chip of [...all].sort((one, other) => Number(one.known) - Number(other.known))) {
      for (const file of files) {
        const pair = `${keyOf(chip)}\n${file.id}\n${role}`;
        if (done.current.has(pair)) continue;
        try {
          const sharing = { ...permissionFor(chip), role, ...(ends ? { expirationTime: ends } : {}) };
          await api.share(file.id, sharing, { sendNotificationEmail: notify, emailMessage: notify ? message : undefined, leafenWarnOutside: !asked || undefined, ...as });
          done.current.add(pair);
        } catch (refused) {
          if (refused instanceof ApiError && (refused.reason === "shareOutWarning" || refused.reason === "sensitiveContentWarning")) {
            setSensitive(refused.reason === "sensitiveContentWarning");
            setOutside(all.filter((each) => !each.known).map((each) => each.name).join(", ") || chip.name);
            return setBusy(false);
          }
          // Those outside come first, so nothing is shared yet.
          if (refused instanceof ApiError && (refused.reason === "shareOutNotPermitted" || refused.reason === "sensitiveContentBlocked")) {
            setStopped(refused.message);
            return setBusy(false);
          }
          left.push(chip);
          why ??= refused;
          break;
        }
      }
    }
    // Those invited at an address, mailed nothing where the server can't: the window says so, and where their links are.
    if (!left.length) return onShared(notify && mail && mail !== "sent" ? all.filter((chip) => !chip.known && !chip.groupId).map((chip) => chip.name) : []);
    // Those shared with leave the field: sharing again goes to the rest only.
    setChips(left);
    setError(saidOf(why));
    setBusy(false);
  };
  const picks = (members ? driveRoles : roles).map((name): Pick => ({
    label: roleName(name, inDrive), hint: members ? driveRoleHint(name) : name === "writer" && files.some(isFolder) ? t("share.role.writerFolder") : undefined,
    choice: true, checked: role === name, onPick: () => (setRole(name), name !== "reader" && files.some(isFolder) && setEnds("")),
  }));
  // On a folder only a viewer's access ends, as the original says under it and makes the role a viewer's; a shared drive's members never do.
  const folders = files.some(isFolder);
  // Once there is one, the line is to change when: the calendar the pencil under the field opens.
  if (!members) {
    picks.push("separator", ends ? { label: t("share.editExpiration"), onPick: () => pencil.current?.click() } : {
      label: t("share.addExpiration"), hint: folders ? t("share.expiryViewers") : undefined,
      onPick: () => (folders && setRole("reader"), setEnds(inThirtyDays())),
    });
  }
  if (members) picks.push(rolesNote());
  const strangers = chips.filter((chip) => !chip.known);
  return (
    <>
      <ShareWindow
        title={title} onBack={onBack} onSettings={onSettings}
        foot={
          <>
            {onCopy && (
              <button className="icon-button" aria-label={t("share.copyLink")} title={t("share.copyLink")} onClick={onCopy}>
                <Icon name="link" size={20} />
              </button>
            )}
            <span className="grow" />
            <button className="text-button" onClick={onBack}>
              {t("share.cancel")}
            </button>
            <button className="share-pill filled" disabled={busy || !chips.length} onClick={() => void share()}>
              {t(notify ? "share.send" : "share.shareButton")}
            </button>
          </>
        }
      >
        <div className="share-adding">
          <PeopleField label={t(members ? "drives.addMembers" : "share.add")} chips={chips} onChips={setChips} />
          <PickButton className="boxed" menuClass={members ? "picks-drive" : ""} label={roleName(role, inDrive)} picks={picks} name={t("share.role")} />
        </div>
        {ends && (
          <div className="share-ends">
            <Icon name="clock" size={20} />
            <span>{t("share.expires", { date: writtenEnd(ends) })}</span>
            <ExpiryButton value={ends} onPick={setEnds} held={(button) => void (pencil.current = button)} />
            <button type="button" className="icon-button small" aria-label={t("share.removeExpiration")} onClick={() => setEnds("")}>
              <Icon name="trash" size={18} />
            </button>
          </div>
        )}
        <Check checked={notify} label={t("share.notify")} onChange={setNotify} />
        {strangers.length > 0 && <p className="share-hint">{invitedHint(notify, mail)}</p>}
        {notify && <MessageField value={message} onChange={setMessage} />}
        {role === "reader" && files.some(holdsComments) && (
          <div className="share-note share-viewers" role="note">
            <Icon name="info" size={20} />
            <span>{t("share.viewersSeeComments")}</span>
          </div>
        )}
        {error && <p className="error-text" role="alert">{error}</p>}
        {files.length > 1 && (
          <div className="share-files">
            {files.map((file) => (
              <FileChip key={file.id} file={file} />
            ))}
          </div>
        )}
      </ShareWindow>
      {stopped && (
        <Confirm title={t("share.stoppedTitle")} yes={t("dialog.ok")} no={null} onNo={() => setStopped("")} onYes={() => setStopped("")}>
          <p>{stopped}</p>
        </Confirm>
      )}
      {outside !== null && (
        <Confirm title={t(sensitive ? "share.sensitiveTitle" : "share.outsideTitle")} yes={t("share.outsideYes")} onNo={() => setOutside(null)} onYes={() => void share(true)}>
          <p>{t(sensitive ? "share.sensitiveBody" : "share.outsideBody", { who: outside, organization })}</p>
        </Confirm>
      )}
    </>
  );
}
