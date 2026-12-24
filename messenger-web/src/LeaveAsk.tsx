// Leaving a private channel: whichever way the reader leaves it — its row's
// menu, its header's, its details, /leave, the channel directory — a window
// asks first, naming it with its lock and saying they then read none of it and
// come back only if invited; Cancel, Esc or a press beside it keeps them in. A
// public channel is left at once, and leaving several together (the sidebar's
// bulk management) asks nothing. Which channels are private is the workspace's
// reading's (channelNames.ts).
import { useState } from "react";

import { AT, ChannelWords, channelText } from "./channelMark";
import { channelLockedNow, channelNameNow } from "./channelNames";
import { Confirm } from "./Confirm";
import { broadcast, useLive } from "./liveBus";
import type { Words } from "./words";

// The answer the open window owes.
let answer: ((yes: boolean) => void) | null = null;

/** Whether the reader goes on leaving a channel: at once for one that isn't
 * private; for a private one, as its window is answered. */
export function askLeave(id: string): Promise<boolean> {
  if (!channelLockedNow(id)) return Promise.resolve(true);
  answer?.(false);
  return new Promise((done) => {
    answer = done;
    broadcast({ type: "ask_leave", id });
  });
}

/** The window, wherever the messenger is open. */
export function LeaveAsk({ t }: { t: Words }) {
  const [id, setId] = useState("");
  useLive((event) => event.type === "ask_leave" && setId(String(event.id)));
  if (!id) return null;
  const close = (yes: boolean) => {
    const done = answer;
    answer = null;
    setId("");
    done?.(yes);
  };
  const said = t("leavePrivateTitle", { channel: AT });
  const name = channelNameNow(id) ?? "";
  return (
    <Confirm
      t={t}
      title={channelText(said, name, true)}
      head={<ChannelWords said={said} name={name} locked marking="always" size={22} />}
      help={t("leavePrivateHelp")}
      yes={t("leavePrivateYes")}
      danger
      onClose={() => close(false)}
      onYes={() => close(true)}
    />
  );
}
