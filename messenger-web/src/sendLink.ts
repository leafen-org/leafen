// Sending something's link in messages, as Slack's windows that share a
// workflow, a canvas or a list do: to channels and to people — the direct
// message with each —, under words of one's own if there are any.
import { act, acted } from "./act";
import type { Taken } from "./Composer";

/** Whether the link went to all of them; what was written comes back in its
 * box when it didn't. */
export async function sendLink(to: string[], address: string, note?: Taken): Promise<boolean> {
  const said = typeof note === "object" ? note : null;
  const linked = { type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "link", url: address }] }] };
  const blocks = said?.blocks ? [...(JSON.parse(said.blocks) as unknown[]), linked] : [linked];
  for (const id of to) {
    let channel = id;
    // A person's: the direct message with them, opened if it isn't.
    if (!/^[CG]/.test(id)) {
      const opened = await acted("conversations.open", { users: id });
      channel = opened.ok ? (opened.channel?.id ?? "") : "";
    }
    if (!channel || !(await act("chat.postMessage", { channel, text: said ? `${said.text}\n${address}` : address, blocks: JSON.stringify(blocks) }))) {
      said?.restore("");
      return false;
    }
  }
  return true;
}
