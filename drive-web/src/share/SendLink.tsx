// What someone who may not share an item can do from its sharing window, as
// the original's: ask its owner to share it with people; where its link opens
// to more than those it was shared with, mail that link to them first. An
// editor kept from sharing it sees who has access, until they choose someone.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useEffect, useState } from "react";
import { type DriveFile } from "../api";
import { isLocked } from "../files/keeping";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { FileChip, openedTo, useOrganization, ViewersNote } from "./GeneralAccess";
import { LetterPage, notSentLine } from "./Letter";
import { MessageField, PickButton, ShareWindow, type Pick } from "./parts";
import { PeopleAccess } from "./PeopleAccess";
import { keyOf, PeopleField, type Chip } from "./PeopleField";
import { roleName, roles, roleVerb } from "./roles";
import { holdersOf, isFolder, readAccess, type Access } from "./sharing";
import { sharingApi, type General } from "./sharingApi";

/** An editor kept from sharing an item still sees whom it is shared with; one who may only read or comment doesn't. */
const seesSharing = (file: DriveFile) => Boolean(file.capabilities?.canEdit || file.capabilities?.canReadRevisions);
const none = new Map<string, never>();

export function SendLink({ files, title, onCopy }: { files: DriveFile[]; title: string; onCopy: () => void }) {
  const { closeDialog, notify, fail, about } = useDrive();
  const [asking, setAsking] = useState(false);
  const [chips, setChips] = useState<Chip[]>([]);
  const [role, setRole] = useState("writer");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [general, setGeneral] = useState<General | null>(null);
  const [access, setAccess] = useState<Access | null>(null);
  const [letter, setLetter] = useState(false);
  const single = files.length === 1 ? files[0] : null;
  useEffect(() => {
    if (!single) return;
    const people = seesSharing(single) ? readAccess([single]).catch(() => null) : null;
    void Promise.all([sharingApi.beside(single.id).catch(() => null), people]).then(([answer, read]) => {
      setAccess(read);
      setGeneral(answer?.leafenGeneral ?? { type: "restricted" });
    });
  }, [single]);
  // Which window it is hangs on who the link opens to: till that is read the page dims, and a spinner says it is coming.
  if (single && !general) return <div className="scrim" aria-busy="true"><span className="dialog-wait" role="progressbar" aria-label={t("app.loading")} /></div>;
  if (single && access && letter) {
    return <LetterPage item={single} people={(access.get(single.id) ?? []).filter((perm) => !perm.pendingInvite)} title={t("share.letterTitle")} onBack={() => setLetter(false)} />;
  }
  /** Asks the owner to share it, where its link opens it to no more than those it was shared with. */
  const ask = single && (asking || general?.type === "restricted") ? single : null;
  /** Who has access, shown until someone is chosen. */
  const shown = access !== null && !chips.length;
  const send = async () => {
    setBusy(true);
    setError("");
    const missed = new Set<string>();
    try {
      if (ask) await sharingApi.askFor(ask.id, chips.map((chip) => (chip.groupId ? { groupId: chip.groupId } : { emailAddress: keyOf(chip) })), role, message);
      else {
        for (const file of files) {
          const { notSent } = await sharingApi.write(file.id, { to: chips.filter((chip) => !chip.groupId).map(keyOf), groupIds: chips.flatMap((chip) => chip.groupId ?? []), message });
          for (const address of notSent) missed.add(address);
        }
      }
    } catch (refused) {
      const line = ask ? null : notSentLine(refused);
      if (!line) fail(refused);
      setError(line ?? "");
      return setBusy(false);
    }
    closeDialog();
    notify(ask ? t("share.askedOwner") : missed.size ? t("share.notSent", { who: [...missed].join(", ") }) : t("share.linkSent"));
  };
  const back = access && chips.length ? () => setChips([]) : undefined;
  return (
    <ShareWindow
      help
      onBack={back}
      title={ask ? t("share.askTitle", { name: fileNameInLine(ask.name) }) : single ? t("share.sendTitle", { name: fileNameInLine(single.name) }) : title}
      note={shown && single ? <ViewersNote files={[single]} access={access} /> : undefined}
      foot={
        <>
          {shown && ask ? (
            <button className="share-pill" onClick={onCopy}>
              <Icon name="link" size={18} /> {t("share.copyLink")}
            </button>
          ) : (
            <button className="icon-button" aria-label={t("share.copyLink")} title={t("share.copyLink")} onClick={onCopy}>
              <Icon name="link" size={20} />
            </button>
          )}
          {single && !ask && (
            <button className="text-button" onClick={() => setAsking(true)}>
              {t("share.askOwner")}
            </button>
          )}
          <span className="grow" />
          {shown ? (
            <button className="share-pill filled" onClick={closeDialog}>{t("share.done")}</button>
          ) : (
            <>
              <button className="text-button" onClick={back ?? closeDialog}>
                {t("share.cancel")}
              </button>
              <button className="share-pill filled" disabled={busy || !chips.length} onClick={() => void send()}>
                {t("share.send")}
              </button>
            </>
          )}
        </>
      }
    >
      <p className="share-lead small">{t(!ask ? "share.sendBody" : seesSharing(ask) ? "share.askBodyOwner" : "share.askBody")}</p>
      <div className="share-adding">
        <PeopleField key={ask ? "ask" : "send"} label={t(ask ? "drives.addMembers" : "share.sendTo")} chips={chips} onChips={setChips} />
        {ask && !shown && <PickButton className="boxed" label={roleName(role, Boolean(ask.driveId))} picks={rolePicks(ask, role, setRole)} name={t("share.role")} />}
      </div>
      {!shown && <MessageField value={message} onChange={setMessage} />}
      {error && <p className="error-text" role="alert">{error}</p>}
      {shown && single && <PeopleAccess shown files={[single]} holders={holdersOf([single], access)} keptOut={null} changes={none} onLetter={() => setLetter(true)} me={about.user} />}
      {general && !back && <GeneralShown general={general} />}
      {single && <LockNote file={single} />}
      {!single && (
        <div className="share-files">
          {files.map((file) => (
            <FileChip key={file.id} file={file} />
          ))}
        </div>
      )}
    </ShareWindow>
  );
}

const rolePicks = (file: DriveFile, role: string, onRole: (role: string) => void) => roles.map((each): Pick => ({
  label: roleName(each, Boolean(file.driveId)), hint: each === "writer" && isFolder(file) ? t("share.role.writerFolder") : undefined, choice: true, checked: role === each, onPick: () => onRole(each),
}));

/** Who an item's link opens to, shown to someone who can't change it. */
function GeneralShown({ general }: { general: General }) {
  const organization = useOrganization();
  const open = general.type !== "restricted";
  return (
    <section className="share-general off">
      <div className="share-section">
        <h3>{t("share.general")}</h3>
      </div>
      <div className="share-row general">
        <span className={`general-mark ${general.type}`} aria-hidden>
          <Icon name={general.type === "anyone" ? "globe" : general.type === "domain" ? "building" : "lock"} size={18} filled={general.type === "domain"} />
        </span>
        <span className="share-names grow">
          <span className="share-name">{general.type === "anyone" ? t("share.anyone") : general.type === "domain" ? openedTo(general, organization) : t("share.restricted")}</span>
          <span className="share-under">
            {open ? t(general.type === "anyone" ? "share.anyoneBody" : "share.organizationBody", { role: roleVerb(general.role ?? "reader") }) : t("share.restrictedBody")}
          </span>
        </span>
        {open && <span className="share-role">{roleName(general.role ?? "reader")}</span>}
      </div>
    </section>
  );
}

/** A locked file says so here, as the original's does to who can't share it. */
const LockNote = ({ file }: { file: DriveFile }) =>
  isLocked(file) ? (
    <div className="share-note">
      <Icon name="info" size={20} /> {t("share.lockedNote")}
    </div>
  ) : null;
