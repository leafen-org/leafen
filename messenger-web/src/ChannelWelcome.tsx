// A channel's beginning, as Slack's: an archived one says so; the two its
// sign-up made say what they are for — the first one welcomes the reader to
// their first channel, the social one asks for a chat — with Slack's cards
// for starting out (connecting apps, inviting the team) where the reader
// lets them (환경설정 › 홈 › "새로운 채널에서 시작하기에 대한 제안 표시"); any
// other, archived or not, begins as a channel someone made (MadeChannelHead).
// Slack's templates card waits for channel templates, and its GIF card isn't
// (no GIF search is offered).
import { useContext } from "react";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import { MadeChannelHead } from "./MadeChannelHead";
import { useMyPref } from "./myPrefs";
import { useNameRules } from "./quick";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export function ChannelWelcome(props: { t: Words; language: string; id: string; name: string; archived?: boolean; me?: string; names: Record<string, string> }) {
  const { t, id, name, archived, me } = props;
  const rules = useNameRules();
  const cards = useMyPref("channel_suggestions") !== "false";
  const user = useContext(PeopleContext).users[me ?? ""];
  let starters: Record<string, string> = {};
  try {
    starters = rules.starters ? (JSON.parse(rules.starters) as Record<string, string>) : {};
  } catch {
    starters = {};
  }
  const kind = starters.first === id ? "first" : starters.social === id ? "social" : "";
  if (!kind || archived) return <MadeChannelHead {...props} />;
  const person = user?.profile?.display_name || user?.real_name || user?.name || "";
  return (
    <>
      <h2 className="m-welcome-big">👋 {kind === "first" ? t("welcomeFirst", { name: person }) : t("welcomeSocial", { channel: name })}</h2>
      <p className="m-welcome-about">{t(kind === "first" ? "welcomeFirstAbout" : "welcomeSocialAbout")}</p>
      {cards && (
        <div className="m-welcome-cards">
          {kind === "first" && (
            <button type="button" className="m-welcome-card" onClick={() => broadcast({ type: "open_tools", open: "apps" })}>
              <strong>{t("welcomeCardApps")}</strong>
              <span>{t("welcomeCardAppsAbout")}</span>
              <span className="m-welcome-card-mark"><I.Apps size={40} /></span>
            </button>
          )}
          <button type="button" className="m-welcome-card" onClick={() => broadcast({ type: "open_invite" })}>
            <strong>{t("welcomeCardInvite")}</strong>
            <span>{t("welcomeCardInviteAbout")}</span>
            <span className="m-welcome-card-mark"><I.PersonPlus size={40} /></span>
          </button>
        </div>
      )}
    </>
  );
}
