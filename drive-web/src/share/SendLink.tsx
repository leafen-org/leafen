// What someone who may not share an item can do from its sharing window: ask
// its owner to share it with people; where its link opens to more than those it
// was shared with, mail that link to them first. An editor kept from sharing it
// sees who has access, until they choose someone. Several items are asked for
// at once, each of its owner, with who their links open them to under them.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useEffect, useState } from "react";
import { type DriveFile } from "../api";
import { isLocked } from "../files/keeping";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { eachItem, told } from "../files/each";
import { EachRoom, FileChip, generalBody, openedTo, useOrganization, ViewersNote } from "./GeneralAccess";
import { LetterPage, notSentLine } from "./Letter";
import { MessageField, PickButton, ShareWindow, type Pick } from "./parts";
import { PeopleAccess } from "./PeopleAccess";
import { keyOf, PeopleField, type Chip } from "./PeopleField";
import { roleName, roles, rolesOn } from "./roles";
import { holdersOf, readAccess, type Access } from "./sharing";
import { sharingApi, type General } from "./sharingApi";
import { listed } from "../i18n/joined";

/** An editor kept from sharing an item still sees whom it is shared with; one who may only read or comment doesn't. */
const seesSharing = (file: DriveFile) => Boolean(file.capabilities?.canEdit || file.capabilities?.canReadRevisions);
const none = new Map<string, never>();
const restricted: General = { type: "restricted" };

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
  /** Of several items, who each one's link opens it to, in their order. */
  const [each, setEach] = useState<General[] | null>(null);
  const single = files.length === 1 ? files[0] : null;
  useEffect(() => {
    if (!single) return;
    const people = seesSharing(single) ? readAccess([single]).catch(() => null) : null;
    void Promise.all([sharingApi.beside(single.id).catch(() => null), people]).then(([answer, read]) => {
      setAccess(read);
      setGeneral(answer?.leafenGeneral ?? { type: "restricted" });
    });
  }, [single]);
  useEffect(() => {
    if (single) return;
    let live = true;
    const read = files.map((file) => sharingApi.beside(file.id).then((answer) => answer.leafenGeneral ?? restricted, () => restricted));
    void Promise.all(read).then((generals) => live && setEach(generals));
    return () => {
      live = false;
    };
  }, [files, single]);
  // Which window it is hangs on who the link opens to: till that is read the page dims, and a spinner says it is coming.
  if (single && !general) return <div className="scrim" aria-busy="true"><span className="dialog-wait" role="progressbar" aria-label={t("app.loading")} /></div>;
  if (single && access && letter) {
    return <LetterPage item={single} people={(access.get(single.id) ?? []).filter((perm) => !perm.pendingInvite)} title={t("share.letterTitle")} onBack={() => setLetter(false)} />;
  }
  /** Asks the owners to share the items: several always; one where its link opens it to no more than those it was shared with. */
  const ask = single ? asking || general?.type === "restricted" : true;
  /** Who has access, shown until someone is chosen. */
  const shown = access !== null && !chips.length;
  const send = async () => {
    setBusy(true);
    setError("");
    const missed = new Set<string>();
    let asked = "";
    try {
      if (ask) {
        const whom = chips.map((chip) => (chip.groupId ? { groupId: chip.groupId } : { emailAddress: keyOf(chip) }));
        // Each item's owner is asked; one refused leaves the others asked, and is told.
        const { done, failed } = await eachItem(files, (file) => sharingApi.askFor(file.id, whom, role, message));
        if (!done.length) throw failed[0].error;
        asked = told(t("share.askedOwner"), failed);
      } else {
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
    notify(ask ? asked : missed.size ? t("share.notSent", { who: listed([...missed]) }) : t("share.linkSent"));
  };
  const back = access && chips.length ? () => setChips([]) : undefined;
  return (
    <ShareWindow
      help
      onBack={back}
      title={!single ? title : t(ask ? "share.askTitle" : "share.sendTitle", { name: fileNameInLine(single.name) })}
      note={shown && single ? <ViewersNote files={[single]} access={access} /> : undefined}
      footStart={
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
        </>
      }
      foot={
        <>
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
      <p className="share-lead small">{t(!ask ? "share.sendBody" : files.every(seesSharing) ? "share.askBodyOwner" : "share.askBody")}</p>
      <div className="share-adding">
        <PeopleField key={ask ? "ask" : "send"} label={t(ask ? "drives.addMembers" : "share.sendTo")} chips={chips} onChips={setChips} />
        {ask && !shown && <PickButton className="boxed" label={rolesOn(files).named(role)} picks={rolePicks(files, role, setRole)} name={t("share.role")} />}
      </div>
      {!shown && <MessageField value={message} onChange={setMessage} />}
      {error && <p className="error-text" role="alert">{error}</p>}
      {shown && single && (
        <PeopleAccess
          shown files={[single]} holders={holdersOf([single], access, about.user.permissionId)} keptOut={null} changes={none}
          onLetter={() => setLetter(true)} me={about.user}
        />
      )}
      {!single && (
        <div className="share-files">
          {files.map((file) => (
            <FileChip key={file.id} file={file} />
          ))}
        </div>
      )}
      {general && !back && <GeneralShown general={general} />}
      {!single && each && <GeneralShown each={files.map((file, at) => [file, each[at]])} />}
      {single && <LockNote file={single} />}
    </ShareWindow>
  );
}

const rolePicks = (files: DriveFile[], role: string, onRole: (role: string) => void) => {
  const { named, hint } = rolesOn(files);
  return roles.map((each): Pick => ({ label: named(each), hint: hint(each), choice: true, checked: role === each, onPick: () => onRole(each) }));
};

/** Who items' links open them to, shown to someone who can't change it: one item's, or each of several under its name. */
function GeneralShown({ general, each }: { general?: General; each?: [DriveFile, General][] }) {
  return (
    <section className="share-general off">
      <div className="share-section">
        <h3>{t("share.general")}</h3>
      </div>
      {general && <GeneralRow general={general} />}
      {each && (
        <EachRoom>
          {each.map(([file, one]) => (
            <div key={file.id} className="share-each">
              <FileChip file={file} />
              <GeneralRow general={one} />
            </div>
          ))}
        </EachRoom>
      )}
    </section>
  );
}

function GeneralRow({ general }: { general: General }) {
  const organization = useOrganization();
  const open = general.type !== "restricted";
  return (
    <div className="share-row general">
      <span className={`general-mark ${general.type}`} aria-hidden>
        <Icon name={general.type === "anyone" ? "globe" : general.type === "domain" ? "building" : "lock"} size={18} filled={general.type === "domain"} />
      </span>
      <span className="share-names grow">
        <span className="share-name">{general.type === "anyone" ? t("share.anyone") : general.type === "domain" ? openedTo(general, organization) : t("share.restricted")}</span>
        <span className="share-under">{generalBody(general)}</span>
      </span>
      {open && <span className="share-role">{roleName(general.role ?? "reader")}</span>}
    </div>
  );
}

/** A locked file says so here, to who can't share it. */
const LockNote = ({ file }: { file: DriveFile }) =>
  isLocked(file) ? (
    <div className="share-note">
      <Icon name="info" size={20} /> {t("share.lockedNote")}
    </div>
  ) : null;
