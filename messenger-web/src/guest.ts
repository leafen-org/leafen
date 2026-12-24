// What a guest's screens offer: a guest — of some channels or of one — browses
// and joins no channel, builds no workflow, invites nobody, deletes no message
// and changes no channel's name, topic or place; a guest of many channels makes
// private channels where the workspace lets them, adds people to a private
// channel they are in and leaves one. The server refuses the rest whatever a
// screen asks (guests.go); these only keep it from being offered. A frontline
// member is kept from what is closed to them (useFrontline) the same way.
import { useContext } from "react";

import { useSignedInID } from "./kept";
import { useMyPref } from "./myPrefs";
import { useNameRules } from "./quick";
import { PeopleContext } from "./usePeople";

export type Guest = "" | "many" | "one";

/** Whether the reader is a guest: "" for a member, "many" of some channels,
 * "one" of one channel. */
export function useGuest(): Guest {
  const { users } = useContext(PeopleContext);
  const me = users[useSignedInID()];
  return me?.is_ultra_restricted ? "one" : me?.is_restricted ? "many" : "";
}

/** Whether the reader is a frontline member: they make, join and leave no channel, add and take out
 * nobody, rename and archive none, begin no huddle, write to nobody outside their channels and make
 * no workflow, canvas or list, install no app and let none act for them. The server says so in
 * their own preferences, and refuses it whatever a screen asks (frontline_limits.go). */
export function useFrontline(): boolean {
  return useMyPref("frontline") === "true";
}

/** Whether the reader builds workflows: neither a guest nor a frontline
 * member does; they run those shared with them. */
export function useMakesWorkflows(): boolean {
  return !useGuest() && !useFrontline();
}

/** Whether the reader may add people to a channel and leave it, as a guest
 * or not; a frontline member neither. */
export function mayAddAndLeave(guest: Guest, channel: { is_private?: boolean }, frontline: boolean): boolean {
  return !frontline && (guest === "" || (guest === "many" && Boolean(channel.is_private)));
}

/** Whether the reader may delete a message, by the account types: their own, but a guest none; any
 * in a channel — an app's bot's among them — as its administrator. A workflow's is its managers'
 * where the workspace says so, which the server decides. */
export function mayDelete(o: { mine: boolean; admin: boolean; guest: Guest; inChannel: boolean }): boolean {
  if (o.guest) return false;
  return o.mine || (o.inChannel && o.admin);
}

/** What channels the reader makes: "any" as a member, "private" as a guest
 * of many channels where the workspace's owners let them (the account types, as they begin), "" as
 * a guest otherwise and as a frontline member. */
export function useChannelMaking(): "any" | "private" | "" {
  const guest = useGuest();
  const frontline = useFrontline();
  const { guestPrivate } = useNameRules();
  if (frontline) return "";
  return guest === "" ? "any" : guest === "many" && guestPrivate ? "private" : "";
}
