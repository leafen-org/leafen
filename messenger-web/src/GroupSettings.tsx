// What a group direct message's (and a channel's) Settings hold beside copying
// names: copying the members' email addresses, and making a group direct
// message a private channel — named, said not to be undone, and what new
// members will read.
import { useContext, useState } from "react";

import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import type { Person } from "./Frame";
import * as I from "./icons";
import { Over } from "./Confirm";
import { useNameRules } from "./quick";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { namesTogether } from "./namesSaid";

/** "멤버 이메일 주소 복사": the addresses the workspace shows, one after another. */
export function CopyEmails(o: { t: Words; ids: string[]; copied: { said: string; copy: (key: string, text: string) => Promise<boolean> } }) {
  const { t } = o;
  const users = useContext(PeopleContext).users;
  const rules = useNameRules();
  if (rules.emails === "none") return null;
  const emails = o.ids.map((id) => users[id]?.profile?.email ?? "").filter(Boolean);
  return (
    <button type="button" className="m-settings-row" onClick={() => void o.copied.copy("emails", emails.join(", "))}>
      {t("copyMemberEmails")}
      {o.copied.said === "emails" && <span className="m-copied-note">{t("copied")}</span>}
    </button>
  );
}

export function GroupToChannel(o: { t: Words; id: string; people: Person[]; onClose: () => void; onDone: () => void }) {
  const { t } = o;
  const [name, setName] = useState("");
  const [refusal, setRefusal] = useState("");
  const who = namesTogether(o.people.map((one) => one.name));
  return (
    <Over onClose={o.onClose}>
      <form
        className="m-modal m-edit-dialog"
        role="dialog"
        aria-label={t("makePrivateTitle")}
        onClick={(event) => event.stopPropagation()}
        onSubmit={async (event) => {
          event.preventDefault();
          const answer = await callMethod("conversations.mpimToPrivate", { channel: o.id, name });
          if (answer.ok) o.onDone();
          else setRefusal(whyWords(t, answer.error));
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("makePrivateTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("groupToPrivateWho", { people: who })}</p>
        <ul className="m-dialog-points">
          <li>{t("groupToPrivateFinal")}</li>
          <li>{t("groupToPrivateNew")}</li>
        </ul>
        <label className="m-field-label" htmlFor="m-group-channel-name">{t("channelNameCard")}</label>
        <div className="m-name-field">
          <I.Lock size={14} />
          <input id="m-group-channel-name" autoFocus value={name} maxLength={80} placeholder={t("groupToPrivateExample")}
            onChange={(event) => setName(event.target.value.toLowerCase().replace(/[\s.]/g, "-"))} />
          <span className="m-dim">{80 - name.length}</span>
        </div>
        <p className="m-dim m-small-note">{t("channelNameRules")}</p>
        {refusal && <p className="m-start-error">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={o.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!name}>{t("groupToPrivateGo")}</button>
        </div>
      </form>
    </Over>
  );
}
