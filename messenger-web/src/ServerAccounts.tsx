// "이 서버 계정에서 추가", in the invite window and the step after a new
// workspace is named: the people who have an account on this server, as the
// server's directory lets one find them, and those of one's other workspaces
// (users.invites.accounts). Those picked come into the invite field as address
// chips; those already in the workspace can't be picked. Nothing outside the
// server is asked.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import type { InviteAccount } from "./invitesWire.generated";
import { Avatar } from "./ui";
import type { Words } from "./words";

/** The link that opens it, beside the field's label. */
export function FromServerLink({ t, onOpen }: { t: Words; onOpen: () => void }) {
  return (
    <button type="button" className="m-from-server" onClick={onOpen}>
      <I.People size={20} /><span>{t("inviteFromServer")}</span>
    </button>
  );
}

export function ServerAccounts(props: { t: Words; taken: string[]; onClose: () => void; onPick: (emails: string[]) => void }) {
  const { t } = props;
  const [find, setFind] = useState("");
  const [people, setPeople] = useState<InviteAccount[] | null>(null);
  const [why, setWhy] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  // Read again as one types, the last word's answer kept.
  useEffect(() => {
    let current = true;
    const soon = window.setTimeout(() => {
      void callMethod("users.invites.accounts", { query: find.trim() }).then((answer) => {
        if (!current) return;
        if (!answer.ok) return setWhy(whyWords(t, answer.error));
        setWhy("");
        setPeople(answer.people);
      });
    }, find ? 150 : 0);
    return () => (current = false, window.clearTimeout(soon));
  }, [find]);
  const taken = new Set(props.taken.map((one) => one.toLowerCase()));
  const toggle = (email: string) => setPicked(picked.includes(email) ? picked.filter((one) => one !== email) : [...picked, email]);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-invite m-server-accounts" role="dialog" aria-label={t("inviteFromServer")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("inviteFromServer")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        <label className="m-server-find">
          <I.Search size={16} />
          <input autoFocus value={find} aria-label={t("inviteFromServerFind")} placeholder={t("inviteFromServerFind")} onChange={(event) => setFind(event.target.value)} />
        </label>
        <div className="m-server-people" role="list" aria-busy={people === null}>
          {why && <small className="m-wf-missing" role="alert">{why}</small>}
          {people?.length === 0 && !why && <p className="m-server-none">{t("inviteFromServerNone")}</p>}
          {people?.map((one) => {
            const there = taken.has(one.email.toLowerCase());
            return (
              <label key={one.id} className="m-server-person" role="listitem" data-member={one.is_member || undefined}>
                <input type="checkbox" checked={there || picked.includes(one.email)} disabled={one.is_member || there} onChange={() => toggle(one.email)} />
                {one.image ? <img className="m-avatar m-avatar-photo" src={one.image} alt="" style={{ width: 36, height: 36 }} aria-hidden="true" /> : <Avatar name={one.name} size={36} />}
                <span className="m-server-person-names"><strong>{one.name}</strong><small>{one.email}</small></span>
                {one.is_member && <span className="m-server-person-note">{t("inviteFromServerMember")}</span>}
              </label>
            );
          })}
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={picked.length === 0} onClick={() => props.onPick(picked)}>{t("add")}</button>
        </div>
      </div>
    </Over>
  );
}
