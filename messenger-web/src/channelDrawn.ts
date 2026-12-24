// A conversation's name, topic or description, its star and whether it is on
// the reader's list, as they change it: drawn at once wherever it shows — the
// sidebar, the open one's header, its details — and the server told after.
// Refused, what it had is drawn again and why is said.
import type { Dispatch, SetStateAction } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import type { Conversation } from "./Frame";
import { askLeave } from "./LeaveAsk";
import { broadcast, useLive } from "./liveBus";
import type { RawChannel } from "./raw";

/** What can be changed of a conversation in a small dialog of its own. */
export type About = "name" | "topic" | "purpose";

/** Draws a change of a conversation's, before the server has it or as it was again. */
export function drawAbout(id: string, what: About, value: string) {
  broadcast({ type: "conversation_drawn", id, what, value });
}

// What is on or off of it.
type Flag = "is_starred" | "is_open" | "is_member";
const isFlag = (what: unknown): what is Flag => what === "is_starred" || what === "is_open" || what === "is_member";
const drawFlag = (id: string, what: Flag, on: boolean) => broadcast({ type: "conversation_drawn", id, what, value: on });

/** Draws a conversation starred or not, before the server has it. */
export function drawStarred(id: string, on: boolean) {
  drawFlag(id, "is_starred", on);
}

/** Stars a conversation or takes its star off; whether it is so now. The
 * sidebar moves it in or out of Starred at once and says so (star_drawn) —
 * quiet, an undo's, says nothing — and back as it was when refused
 * (star_refused). */
export async function starConversation(id: string, add: boolean, quiet = false): Promise<boolean> {
  drawFlag(id, "is_starred", add);
  broadcast({ type: "star_drawn", id, add, quiet });
  const answer = await callMethod(add ? "stars.add" : "stars.remove", { channel: id });
  if (answer.ok || answer.error === (add ? "already_starred" : "not_starred")) return true;
  drawFlag(id, "is_starred", !add);
  broadcast({ type: "star_refused", id, add });
  broadcast({ type: "refused", why: answer.error, detail: "" });
  return false;
}

/** A conversation being opened: a code channel the reader had taken off their list is on it again. */
export function openedAgain(channel: RawChannel | undefined): RawChannel | undefined {
  if (!channel || channel.is_open !== false || channel.record_channel?.record_type !== "agent_channel") return channel;
  drawFlag(channel.id, "is_open", true);
  void act("conversations.open", { channel: channel.id }, () => drawFlag(channel.id, "is_open", false));
  return channel;
}

/** Takes a direct message or a code channel off the reader's list; whether it went. */
export function closeConversation(id: string): Promise<boolean> {
  drawFlag(id, "is_open", false);
  return act("conversations.close", { channel: id }, () => drawFlag(id, "is_open", true));
}

/** Leaves a channel, off the reader's list at once; whether they left. A
 * private one is asked about first (LeaveAsk.tsx) unless it was. */
export async function leaveConversation(id: string, asked = false): Promise<boolean> {
  if (!asked && !(await askLeave(id))) return false;
  drawFlag(id, "is_member", false);
  return act("conversations.leave", { channel: id }, () => drawFlag(id, "is_member", true));
}

/** A conversation as it is with that change. */
export function withAbout<Of extends RawChannel>(channel: Of, what: About, value: string): Of {
  if (what === "name") return { ...channel, name: value };
  return { ...channel, [what]: { creator: "", last_set: 0, ...channel[what], value } };
}

/** Draws such changes on the sidebar's conversations and the open one. */
export function useAboutDrawn(patch: (id: string, how: (channel: RawChannel) => RawChannel) => void, setCurrent: Dispatch<SetStateAction<Conversation | null>>) {
  useLive((event) => {
    if (event.type !== "conversation_drawn") return;
    const id = String(event.id);
    const flag = event.what;
    if (isFlag(flag)) return patch(id, (old) => ({ ...old, [flag]: event.value === true }));
    const what = event.what as About;
    const value = String(event.value);
    patch(id, (old) => withAbout(old, what, value));
    if (what === "purpose") return;
    setCurrent((now) => {
      if (now?.id !== id) return now;
      if (now.kind === "channel") return { ...now, [what]: value };
      return now.kind === "group" && what === "name" ? { ...now, name: value } : now;
    });
  });
}
