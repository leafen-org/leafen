// Someone of the server in none of its messenger's workspaces, as Slack
// shows a person signed in to no workspace: those their email address or
// their openness lets them join, those they may ask to join, and else that
// an invitation brings them in. An account alone puts nobody in one.
import { useState } from "react";

import "./joinable.css";
import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import { initials } from "./ui";
import type { Words } from "./words";

export type Joinable = {
  id: string;
  name: string;
  icon?: { image_132?: string };
  // The API's words: "open", "invite_only" (by request), "closed", "unlisted".
  discoverability: string;
  is_member: boolean;
  member_count: number;
  // One their email address lets them into (an approved domain), or an
  // invitation to it waits in.
  can_join?: boolean;
};

export function JoinableWorkspaces({ t, teams }: { t: Words; teams: Joinable[] }) {
  const [busy, setBusy] = useState("");
  const [asked, setAsked] = useState<string[]>([]);
  const [why, setWhy] = useState("");
  const joins = (one: Joinable) => one.discoverability === "open" || Boolean(one.can_join);
  const shown = teams.filter((one) => !one.is_member && (joins(one) || one.discoverability === "invite_only"));
  // Joining opens the messenger in it; asking says the request went.
  const act = async (method: "workspaces.join" | "workspaces.request", id: string) => {
    setBusy(id);
    setWhy("");
    const answer = await callMethod(method, { team_id: id });
    setBusy("");
    if (!answer.ok) return setWhy(answer.error);
    if (method === "workspaces.request") setAsked((now) => [...now, id]);
    else window.location.reload();
  };
  return (
    <div className="m-start">
      <div className="m-start-card">
        <h1>{t(shown.length > 0 ? "joinableTitle" : "joinableNoneTitle")}</h1>
        <p>{t(shown.length > 0 ? "joinableHelp" : "joinableNone")}</p>
        {shown.length > 0 && (
          <ul className="m-joinable" aria-label={t("joinableTitle")}>
            {shown.map((one) => (
              <li key={one.id}>
                <span className="m-joinable-icon">{one.icon?.image_132 ? <img src={one.icon.image_132} alt="" aria-hidden="true" /> : initials(one.name)}</span>
                <span className="m-joinable-name">
                  <strong>{one.name}</strong>
                  <small>{t("activeMembers", { count: String(one.member_count) })}</small>
                </span>
                {joins(one) ? (
                  <button type="button" className="m-green" disabled={busy === one.id} onClick={() => void act("workspaces.join", one.id)}>{t("join")}</button>
                ) : (
                  <button type="button" className="m-outline" disabled={busy === one.id || asked.includes(one.id)} onClick={() => void act("workspaces.request", one.id)}>
                    {t(asked.includes(one.id) ? "requestSent" : "requestToJoin")}
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
        {why && <p className="m-start-error" role="alert">{whyWords(t, why)}</p>}
      </div>
    </div>
  );
}
