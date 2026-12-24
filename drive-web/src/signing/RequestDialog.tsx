// Asks for the signatures: the request's name, each signer's address, a
// message, the trail's language and reminders. A copy of the PDF is made for
// it, which the signers sign. The window goes as it is sent, a spinner in its
// place, and is back with all that was filled in where it is refused.
import { useState } from "react";
import { windowGoesItself } from "@leafen/shared-web/appWindow";
import { api, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { shownKind } from "../format";
import { language, t } from "../i18n";
import { KindIcon, Icon } from "../icons";
import { ApiError, saidOf } from "../refusals";
import { folderPath } from "../router";
import { keyOf, PeopleField, type Chip } from "../share/PeopleField";
import { Confirm, Field, MessageField, PickButton } from "../share/parts";
import { openPlace } from "../shell/openPlace";
import { useDrive } from "../state";
import "../files/approvals.css";
import { SignerName } from "./FieldLayer";
import { signaturesApi, type Places, type Signature } from "./signatures";
import { namesTogether } from "../i18n/joined";

const languages = [["ko", "한국어"], ["en", "English"]] as const;

/** The document's name with the moment it is asked of. */
function titleOf(name: string): string {
  const now = new Date();
  const time = now.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
  const day = now.toLocaleDateString(language(), { year: "2-digit", month: "numeric", day: "numeric" });
  return `${name.replace(/\.pdf$/iu, "")} - ${day} ${time}.pdf`;
}

export function RequestDialog({ file, places, source, onAsked }: { file: DriveFile; places: Places; source?: { id: string; revision?: string }; onAsked: () => void }) {
  const { about, openDialog, closeDialog, notify } = useDrive();
  const asks = places.signers.map((_, signer) => signer).filter((signer) => places.fields.some((field) => field.signer === signer));
  const [title, setTitle] = useState(() => titleOf(file.name));
  const [who, setWho] = useState<Record<number, Chip | undefined>>({});
  const [message, setMessage] = useState("");
  const [tongue, setTongue] = useState<string>(language().startsWith("ko") ? "ko" : "en");
  const [remind, setRemind] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [outside, setOutside] = useState<string[] | null>(null);
  const unsigned = asks.filter((signer) => !places.fields.some((field) => field.signer === signer && field.type === "signature"));
  const ready = title.trim() && asks.every((signer) => who[signer]) && !unsigned.length;
  /** Whom a chip names; the person's own address is themselves. */
  const named = (chip?: Chip): string => (chip?.address?.toLowerCase() === about.user.emailAddress.toLowerCase() ? about.user.permissionId : chip ? keyOf(chip) : "") ?? "";
  const send = async (warn: boolean) => {
    setBusy(true);
    setError("");
    setOutside(null);
    let made: Signature;
    try {
      made = await signaturesApi.request(file.id, {
        ...places, title: title.trim(), signerEmails: places.signers.map((_, signer) => named(who[signer])), message: message.trim(), language: tongue, remind, leafenWarnOutside: warn,
        sourceId: source?.id, sourceRevisionId: source?.revision,
      });
    } catch (refused) {
      setBusy(false);
      if (warn && refused instanceof ApiError && refused.reason === "shareOutWarning") return setOutside(refused.about ?? []);
      return setError(saidOf(refused));
    }
    // It went: what follows only tells where it is.
    const read = (id?: string) => (id ? api.get(id).catch(() => undefined) : undefined);
    const copy = await read(made.fileId);
    const parent = copy?.parents?.[0];
    const place = await read(parent === about.rootFolderId ? undefined : parent);
    onAsked();
    if (copy) return openDialog(<AskedDialog file={copy} place={place} />);
    closeDialog();
    notify(t("sign.asked"));
  };
  if (busy) return <Sending />;
  return (
    <>
      <Dialog
        wide="approval"
        title={<span className="approval-title"><Icon name="signature" size={24} /> {t("sign.ask")}</span>}
        onClose={() => !outside && closeDialog()}
        actions={
          <>
            <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
            <button className="share-pill filled" disabled={!ready} onClick={() => void send(true)}>{t("sign.send")}</button>
          </>
        }
      >
        <Field label={t("sign.documentName")} filled={Boolean(title)} className="sign-name-field">
          <input aria-label={t("sign.documentName")} autoFocus required maxLength={255} value={title} onChange={(event) => setTitle(event.target.value)} />
        </Field>
        {asks.map((signer) => (
          <div key={signer} className="sign-who">
            <SignerName places={places} signer={signer} />
            <PeopleField focus={false} groups={false} self typed most={1} label={t("sign.signerAddress")} chips={who[signer] ? [who[signer]] : []} onChips={(chips) => setWho({ ...who, [signer]: chips[0] })} />
          </div>
        ))}
        <p className="approval-must">{t("sign.everyoneSigns")}</p>
        {unsigned.length > 0 && <p className="error-text" role="alert">{t("sign.withoutSignature", { name: namesTogether(unsigned.map((signer) => places.signers[signer])) })}</p>}
        <MessageField label={t("sign.message")} value={message} onChange={setMessage} />
        <div className="share-field filled sign-language">
          <span className="share-field-label" aria-hidden>{t("sign.trailLanguage")}</span>
          <PickButton
            name={t("sign.trailLanguage")} start label={languages.find(([code]) => code === tongue)?.[1]}
            picks={languages.map(([code, name]) => ({ label: name, choice: true, checked: code === tongue, onPick: () => setTongue(code) }))}
          />
        </div>
        <label className="sign-remind">
          <input type="checkbox" role="switch" checked={remind} onChange={(event) => setRemind(event.target.checked)} />
          {t("sign.remind")}
          <span data-tip={t("sign.remindHint")}><Icon name="info" size={20} label={t("sign.remindHint")} /></span>
        </label>
        <p className="approval-note">
          <Icon name="info" size={20} /> <span>{t("sign.copyNote", { address: about.user.emailAddress || about.user.displayName })}</span>
        </p>
        {error && <p className="error-text" role="alert">{error}</p>}
      </Dialog>
      {outside && (
        <Confirm title={t("share.outsideTitle")} yes={t("share.outsideYes")} onYes={() => void send(false)} onNo={() => setOutside(null)}>
          <p>{t("share.outsideBody", { who: namesTogether(outside), organization: about.leafenOrganization?.name || t("share.organizationDefault") })}</p>
        </Confirm>
      )}
    </>
  );
}

/** The window's place while the request goes: it keeps the keyboard, so that nothing under it is pressed meanwhile. */
function Sending() {
  const keyboard = useDialogKeyboard("");
  return (
    <div className="scrim">
      <div className="sign-sending" {...keyboard} aria-label={t("sign.sending")} aria-busy="true"><span className="dialog-wait" role="progressbar" aria-label={t("sign.sending")} /></div>
    </div>
  );
}

/** Says the request went, where its PDF is, and who sees it there. Both open beside this page. */
function AskedDialog({ file, place }: { file: DriveFile; /** The folder it is in, unless that is the person's own drive or not seen by them. */ place?: DriveFile }) {
  const { about, closeDialog } = useDrive();
  const own = file.parents?.[0] === about.rootFolderId;
  const open = (path: string) => {
    // In the app the window itself goes there.
    if (windowGoesItself()) closeDialog();
    openPlace(path);
  };
  return (
    <Dialog wide="asked" title={t("sign.asked")} actions={<button className="pill-button primary" onClick={closeDialog}>{t("dialog.ok")}</button>}>
      <p>{t("sign.askedBody")}</p>
      <div className="sign-asked">
        {(own || place) && (
          <button className="sign-place" onClick={() => open(folderPath(place?.id ?? about.rootFolderId, about.rootFolderId))}>
            {own ? <Icon name="drive" size={20} /> : <KindIcon kind="folder" size={20} />}<span>{own ? t("nav.myDrive") : place?.name}</span>
          </button>
        )}
        <button className="sign-place" onClick={() => open(`/drive/file/d/${file.id}/view`)}>
          <KindIcon kind={shownKind(file)} size={20} /><span>{file.name}</span>
        </button>
      </div>
      {(own || place) && <p className="sign-seen">{t("sign.askedSeen")}</p>}
    </Dialog>
  );
}
