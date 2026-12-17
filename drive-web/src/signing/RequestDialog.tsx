// Asks for the signatures: the request's name, each signer's address, a
// message, the trail's language and reminders. A copy of the PDF is made for
// it, which the signers sign.
import { useState } from "react";
import { api, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { shownKind } from "../format";
import { language, t } from "../i18n";
import { KindIcon, Icon } from "../icons";
import { ApiError, saidOf } from "../refusals";
import { go, folderPath } from "../router";
import { keyOf, PeopleField, type Chip } from "../share/PeopleField";
import { Confirm, Field, MessageField, PickButton } from "../share/parts";
import { useDrive } from "../state";
import "../files/approvals.css";
import { SignerName } from "./FieldLayer";
import { signaturesApi, type Places, type Signature } from "./signatures";

const languages = [["ko", "한국어"], ["en", "English"]] as const;

/** The document's name with the moment it is asked of, as the original names a request. */
function titleOf(name: string): string {
  const now = new Date();
  const time = now.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
  const day = now.toLocaleDateString(language(), { year: "2-digit", month: "numeric", day: "numeric" });
  return `${name.replace(/\.pdf$/iu, "")} - ${day} ${time}.pdf`;
}

export function RequestDialog({ file, places, source, onAsked }: { file: DriveFile; places: Places; source?: { id: string; revision?: string }; onAsked: (made: Signature) => void }) {
  const { about, openDialog, closeDialog } = useDrive();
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
    try {
      const made = await signaturesApi.request(file.id, {
        ...places, title: title.trim(), signerEmails: places.signers.map((_, signer) => named(who[signer])), message: message.trim(), language: tongue, remind, leafenWarnOutside: warn,
        sourceId: source?.id, sourceRevisionId: source?.revision,
      });
      onAsked(made);
      const copy = await api.get(made.fileId);
      openDialog(<AskedDialog file={copy} />);
    } catch (refused) {
      setBusy(false);
      if (warn && refused instanceof ApiError && refused.reason === "shareOutWarning") return setOutside(refused.about ?? []);
      setOutside(null);
      setError(saidOf(refused));
    }
  };
  return (
    <>
      <Dialog
        wide="approval"
        title={<span className="approval-title"><Icon name="signature" size={24} /> {t("sign.askTitle")}</span>}
        onClose={() => !outside && closeDialog()}
        actions={
          <>
            <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
            <button className="share-pill filled" disabled={!ready || busy} onClick={() => void send(true)}>{t("sign.send")}</button>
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
        {unsigned.length > 0 && <p className="error-text" role="alert">{t("sign.withoutSignature", { name: unsigned.map((signer) => places.signers[signer]).join(", ") })}</p>}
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
          <span data-tip={t("sign.remindHint")}><Icon name="info" size={18} label={t("sign.remindHint")} /></span>
        </label>
        <p className="approval-note">
          <Icon name="info" size={20} /> <span>{t("sign.copyNote", { address: about.user.emailAddress || about.user.displayName })}</span>
        </p>
        {busy && !outside && <p className="muted sign-progress" role="status">{t("sign.sending")}</p>}
        {error && <p className="error-text" role="alert">{error}</p>}
      </Dialog>
      {outside && (
        <Confirm title={t("share.outsideTitle")} yes={t("share.outsideYes")} busy={busy} onYes={() => void send(false)} onNo={() => setOutside(null)}>
          <p>{t("share.outsideBody", { who: outside.join(", "), organization: about.leafenOrganization?.name || t("share.organizationDefault") })}</p>
        </Confirm>
      )}
    </>
  );
}

/** Says the request went, and where its PDF is. */
function AskedDialog({ file }: { file: DriveFile }) {
  const { about, closeDialog } = useDrive();
  const parent = file.parents?.[0];
  return (
    <Dialog title={t("sign.asked")} actions={<button className="pill-button primary" onClick={closeDialog}>{t("dialog.ok")}</button>}>
      <p className="dialog-text">{t("sign.askedBody")}</p>
      <div className="sign-asked">
        {parent && (
          <button className="outline-button" onClick={() => (closeDialog(), go(folderPath(parent, about.rootFolderId)))}>
            {parent === about.rootFolderId ? <Icon name="drive" size={18} /> : <KindIcon kind="folder" size={18} />} {parent === about.rootFolderId ? t("nav.myDrive") : t("sign.itsFolder")}
          </button>
        )}
        <button className="outline-button" onClick={() => (closeDialog(), go(`/drive/file/d/${file.id}/view`))}>
          <KindIcon kind={shownKind(file)} size={18} /> {file.name}
        </button>
      </div>
    </Dialog>
  );
}
