// The page handing the workspace on to another primary owner: what it means at
// the left, whom at the right, and then the person proves again that it is
// them, in the window every service shares (shared-web/reauthWindow).
import { useEffect, useState } from "react";
import { askReauth } from "@leafen/shared-web/reauthWindow";
import { REAUTH_REQUIRED } from "@leafen/shared-web/reauth";

import { callMethod, callProven, list } from "./adminCalls";
import { whyWords } from "../FailedLine";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { AdminHead, type AdminShared } from "./AdminPage";
import type { Member } from "./Members";

const FULL = ["owner", "admin", "member"];

export default function TransferOwnership({ t, language, workspace, me, say, onPart }: AdminShared) {
  const [people, setPeople] = useState<Choice[] | null>(null);
  const [action, setAction] = useState("");
  const [to, setTo] = useState<string[]>([]);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void Promise.all([callMethod("admin.workspace.ownership"), callMethod("admin.users.list")]).then(([mine, members]) => {
      if (!mine.ok) return setWhy(whyWords(t, mine.error));
      if (!mine.can_transfer) return setWhy(t("ownTransferOwner"));
      if (!members.ok) return setWhy(whyWords(t, members.error));
      setAction(String(mine.action));
      // A full member with an account here: not a guest, one who left, or one invited who hasn't come.
      const may = (list<Member>(members, "users") ?? []).filter((one) => one.id !== me && one.is_active && !one.is_invited_user && FULL.includes(one.role));
      setPeople(may.map((one) => ({ id: one.id, name: one.full_name || one.username || one.id, note: one.email })));
    });
  }, [t, me]);
  const name = people?.find((one) => one.id === to[0])?.name ?? "";
  const hand = async () => {
    const proof = await askReauth({ action, title: t("ownTransferAsk", { name }), words: t("ownTransferForGood"), confirm: t("ownTransferYes"), danger: true, language });
    if (proof === null) return;
    setGoing(true);
    setWhy("");
    const answer = await callProven("admin.workspace.transferOwnership", { user_id: to[0]! }, proof);
    setGoing(false);
    if (!answer.ok) return setWhy(answer.error === REAUTH_REQUIRED ? t("ownTransferAgain") : whyWords(t, answer.error));
    say(t("ownTransferred", { name }));
    onPart("members");
  };
  return (
    <>
      <AdminHead title={t("ownTransfer")} />
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      {people && (
        <section className="m-transfer-card">
          <div>
            <h2>{t("ownTransferForGood")}</h2>
            <p>{t("ownTransferNow")}</p>
            <p>{t("ownTransferMeans", { workspace })}</p>
          </div>
          <div>
            <div className="m-wf-field">
              <span>{t("ownTransferTo")}</span>
              <PeoplePicker t={t} label={t("ownTransferTo")} placeholder={t("findMembers")} choices={people} picked={to} opens onPick={(ids) => setTo(ids.slice(-1))} />
              {people.length === 0 && <small className="m-dim">{t("ownTransferNobody")}</small>}
            </div>
            <div className="m-delete-buttons">
              <button type="button" className="m-red" disabled={to.length === 0 || going} onClick={() => void hand()}>{t("ownTransferYes")}</button>
              <button type="button" className="m-outline" onClick={() => onPart("members")}>{t("cancel")}</button>
            </div>
          </div>
        </section>
      )}
    </>
  );
}
