// A channel's beginning, as Slack's: an archived one says so; the two its
// sign-up made say what they are for — the first one welcomes the reader to
// their first channel, the social one asks for a chat — with Slack's cards
// for starting out (a template for the first, connecting apps, inviting the
// team — HeadCards.tsx) where the reader lets them (환경설정 › 홈 › "새로운
// 채널에서 시작하기에 대한 제안 표시"); any other, archived or not, begins as
// a channel someone made (MadeChannelHead). Slack's GIF card isn't (no GIF
// search is offered).
import { useContext } from "react";

import { HeadCard, HeadCards } from "./HeadCards";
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
        <HeadCards tall>
          {kind === "first" && (
            <HeadCard tone="yellow" title={t("welcomeCardTemplates")} about={t("welcomeCardTemplatesAbout")} mark={<I.Copy size={48} />}
              onClick={() => broadcast({ type: "open_channel_templates", channel: id })} />
          )}
          {kind === "first" && (
            <HeadCard tone="blue" title={t("welcomeCardApps")} about={t("welcomeCardAppsAbout")} mark={<I.Apps size={48} />} onClick={() => broadcast({ type: "open_tools", open: "apps" })} />
          )}
          <HeadCard tone="purple" title={t("welcomeCardInvite")} about={t("welcomeCardInviteAbout")} mark={<I.PersonPlus size={48} />} onClick={() => broadcast({ type: "open_invite" })} />
        </HeadCards>
      )}
    </>
  );
}
