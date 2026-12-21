// Someone's contact a message shares, as Slack's: their photo, name and
// organization in a card; over it, as it is pointed at, "메시지" — a direct
// message with them — and "연락처 공유…", which shares it on. Their name
// opens their profile. Someone this server doesn't know (of a third
// organization) is shown by name alone, with nothing to press.
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { SharedContact } from "./Message";
import { Avatar } from "./ui";
import type { Words } from "./words";

export function ContactCard({ t, contact, preview }: { t: Words; contact: SharedContact; preview?: boolean }) {
  const id = contact.id;
  return (
    <div className="m-contact-card">
      <Avatar name={contact.name} size={36} id={id} />
      <span className="m-contact-words">
        {id && !preview ? (
          <button type="button" className="m-contact-name" onClick={() => broadcast({ type: "open_profile", user: id })}>{contact.name}</button>
        ) : (
          <strong className="m-contact-name">{contact.name}</strong>
        )}
        {contact.org && <small>{contact.org}</small>}
      </span>
      {id && !preview && (
        <span className="m-contact-tools">
          <button type="button" className="m-icon-button" aria-label={t("messageWord")} title={t("messageWord")} onClick={() => broadcast({ type: "message_person", user: id })}><I.Bubbles size={18} /></button>
          <button type="button" className="m-icon-button" aria-label={t("shareContactOn")} title={t("shareContactOn")}
            onClick={() => broadcast({ type: "share_contact", user: id, name: contact.name, org: contact.org })}><I.Forward size={18} /></button>
        </span>
      )}
    </div>
  );
}
