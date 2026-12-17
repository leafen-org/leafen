// The original's Request access window, from the head of a file someone may
// only read or comment on: the access asked for and a word to the owner,
// whom the drive tells.
import { useState } from "react";
import { CaretDownIcon } from "@leafen/shared-web/icons";
import { requestAccess, type Role } from "./api";
import { t, type MessageKey } from "./i18n";
import { saidOf } from "./refusals";

const names: Record<Role, MessageKey> = { reader: "access.reader", commenter: "access.commenter", writer: "access.writer" };

export function AccessRequest({ fileId, owner, roles, onClose, onSent }: {
  fileId: string;
  /** Whom the request goes to: the file's owner, or no one named for a shared drive's. */
  owner?: string;
  /** The access that is more than the person has. */
  roles: Role[];
  onClose: () => void;
  onSent: (told: string) => void;
}) {
  const [role, setRole] = useState<Role>("writer");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const send = async () => {
    setBusy(true);
    try {
      await requestAccess(fileId, role, message.trim());
      onSent(t("access.sent"));
    } catch (error) {
      setFailed(saidOf(error));
      setBusy(false);
    }
  };
  return (
    <div className="scrim">
      <form className="dialog" role="dialog" aria-modal="true" aria-labelledby="access-title"
        onKeyDown={(event) => event.key === "Escape" && onClose()} onSubmit={(event) => (event.preventDefault(), void send())}>
        <h2 id="access-title">{t("access.title")}</h2>
        <span className="select">
          <select value={role} aria-label={t("access.role")} autoFocus onChange={(event) => setRole(event.target.value as Role)}>
            {roles.map((one) => <option key={one} value={one}>{t(names[one])}</option>)}
          </select>
          <CaretDownIcon size={16} />
        </span>
        <div className="field">
          <span>{t("access.goesTo")}</span>
          {owner && <span className="owner-chip">{owner}</span>}
        </div>
        <textarea rows={3} placeholder={t("access.message")} aria-label={t("access.message")} value={message} onChange={(event) => setMessage(event.target.value)} />
        {failed && <p role="alert">{failed}</p>}
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={busy}>{t("access.send")}</button>
        </div>
      </form>
    </div>
  );
}
