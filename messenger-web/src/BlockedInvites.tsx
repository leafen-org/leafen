// 환경설정 › 비공개 및 가시성 › "차단한 초대", as Slack's: whose invitations
// to shared channels one takes no more. Slack has its support let them
// again; here one's own server keeps the list, and each is let again on it.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { ReadFailed, whyWords } from "./FailedLine";
import * as I from "./icons";
import type { Words } from "./words";

type Blocked = { id: string; name: string; team_name: string };

export function BlockedInvites({ t }: { t: Words }) {
  const [blocked, setBlocked] = useState<Blocked[] | null>(null);
  const [why, setWhy] = useState("");
  const [refused, setRefused] = useState("");
  const read = async () => {
    const answer = await callMethod("users.blockedInviters.list");
    if (answer.ok) (setBlocked(answer.blocked as Blocked[]), setWhy(""));
    else setWhy(answer.error);
  };
  useEffect(() => void read(), []);
  const allow = async (one: Blocked) => {
    const answer = await callMethod("users.blockedInviters.remove", { id: one.id });
    if (answer.ok) (setRefused(""), setBlocked((now) => now?.filter((other) => other.id !== one.id) ?? null));
    else setRefused(answer.error);
  };
  return (
    <>
      <h3>{t("blockedInvites")}</h3>
      <p>{t("blockedInvitesHint")}</p>
      {why && <ReadFailed t={t} why={why} words={t("listFailed")} onRetry={() => void read()} />}
      {refused && <p className="m-field-error" role="alert">{whyWords(t, refused)}</p>}
      {blocked?.length === 0 && <div className="m-pref-empty"><I.Info size={16} /><span>{t("blockedInvitesNone")}</span></div>}
      {blocked?.map((one) => (
        <div key={one.id} className="m-vip-row">
          <span className="m-blocked-who"><strong>{one.name}</strong><small className="m-dim">{one.team_name}</small></span>
          <span className="m-vip-end">
            <button type="button" className="m-plain m-small" onClick={() => void allow(one)}>{t("unblockInvites")}</button>
          </span>
        </div>
      ))}
    </>
  );
}
