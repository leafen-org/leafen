// The reader's VIPs, for every screen that shows them (the sidebar's
// section, a direct message's VIP button, the preferences).
import { broadcast } from "./liveBus";
import { setListed, useMyPref } from "./myPrefs";

export function useVips(): { ids: string[]; section: boolean } {
  const list = useMyPref("vip_users");
  const section = useMyPref("vip_section");
  return { ids: list.split(",").filter(Boolean), section: section !== "false" };
}

/** Puts someone — or an app, or a workflow (named, as no one's name says it) — on the reader's VIP list, or takes them off. */
export async function setVip(id: string, on: boolean, name?: string) {
  const kept = await setListed("vip_users", id, on);
  // Said at the corner, as Slack's "VIP에 …님이 추가됨".
  if (kept) broadcast({ type: "vip_changed", user: id, on, name });
  return kept;
}
