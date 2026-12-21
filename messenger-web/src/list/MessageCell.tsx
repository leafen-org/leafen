// A message in a list's message field, as Slack's: a card with its writer's
// face, name and words, read once by its link — as its cell is drawn, so a
// long list reads those in sight — and kept; pressed, the message opens.
// Until it is read, or where it can't be, the link's words stand.
import { useEffect, useState } from "react";

import { ownAddress } from "../address";
import { callMethod } from "../api";
import { plainText } from "../mrkdwn";
import { Avatar } from "../ui";

type Found = { user: string; text: string } | null;
const read = new Map<string, Promise<Found>>();

// Answers that say nothing of the message — no answer, the server busy —
// are not kept: the cell asks again when it is drawn again.
const passing = (why: string) => why === "network" || why === "ratelimited" || /^http_(5\d\d|429)$/.test(why);

async function find(link: string): Promise<Found> {
  const at = ownAddress(link);
  if (at.kind !== "message") return null;
  const asked = at.thread && at.thread !== at.ts
    ? await callMethod("conversations.replies", { channel: at.channel, ts: at.thread, latest: at.ts, oldest: at.ts, inclusive: "true", limit: "1" })
    : await callMethod("conversations.history", { channel: at.channel, latest: at.ts, oldest: at.ts, inclusive: "true", limit: "1" });
  if (!asked.ok && passing(asked.error)) read.delete(link);
  if (!asked.ok) return null;
  const one = ((asked.messages as { ts: string; user?: string; text?: string }[]) ?? []).find((message) => message.ts === at.ts);
  return one ? { user: one.user ?? "", text: one.text ?? "" } : null;
}

export function MessageCell(props: { link: string; names: Record<string, string>; fallback: string; onOpen: () => void }) {
  const [found, setFound] = useState<Found>(null);
  useEffect(() => {
    let live = true;
    if (!read.has(props.link)) read.set(props.link, find(props.link));
    void read.get(props.link)!.then((one) => live && setFound(one));
    return () => void (live = false);
  }, [props.link]);
  const name = found ? (props.names[found.user] ?? "") : "";
  return (
    <button type="button" className={found ? "m-cell-message" : "m-cell-link"} onClick={(event) => (event.stopPropagation(), props.onOpen())}>
      {found ? (
        <>
          <Avatar name={name} id={found.user} size={20} />
          <span><strong>{name}</strong> {plainText(found.text, props.names)}</span>
        </>
      ) : props.fallback}
    </button>
  );
}
