// The beginning of an agent's code channel: its name big, that it is one and
// whose — the agent reads and may answer whatever is said in it — and, small
// under it, that what is said there goes to that agent's app. No cards: what
// is done there is asked of the agent.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { useChannelLocked } from "./channelMark";
import { useCodeChannel } from "./CodeChannel";
import * as I from "./icons";
import { UserMention } from "./UserMention";
import type { Words } from "./words";
import "./channelHead.css";

export function CodeHead({ t, id, name, archived, me, names }: { t: Words; id: string; name: string; archived?: boolean; me?: string; names: Record<string, string> }) {
  const agent = useCodeChannel(id)?.agent_user_id ?? "";
  const locked = useChannelLocked(id);
  const called = names[agent] ?? "";
  return (
    <div className="m-made-head m-code-start">
      <h2 className="m-made-title">
        {archived ? <I.Archive size={26} /> : locked ? <I.Lock size={26} /> : <I.Hash size={26} />}<bdi>{archived ? t("archivedName", { channel: name }) : name}</bdi>
      </h2>
      {agent && (
        <>
          <p className="m-made-about">{sentencePlaces({ agent: <UserMention id={agent} name={called || agent} me={me ?? ""} /> }, (at) => t("codeHeadAbout", at))}</p>
          <p className="m-code-terms">{t("codeHeadTerms", { agent: called })}</p>
        </>
      )}
    </div>
  );
}
