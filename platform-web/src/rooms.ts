// What a screen asks of its app's rooms, and what it is told to say of one,
// alike for someone with an account (screen.ts) and a guest (guest.ts).
import { refusal } from "./refusals";

/** A room's name: one joined by its name, or one only a pass opens ("board:42"). */
export const roomName = /^([A-Za-z0-9_-]{1,40}:)?[A-Za-z0-9_-]{1,64}$/u;

/** One only a pass opens, which an action hands its screen, a guest's too. */
export const passedRoom = (name: unknown): boolean => typeof name === "string" && name.includes(":") && roomName.test(name);

/** What a room's ticket is asked with, of what the screen gave: the ticket it came in by before, its pass, and the document it knew. */
export function roomAsked(given: { again?: unknown; pass?: unknown; life?: unknown }): Record<string, string> {
  return Object.fromEntries(Object.entries(given).filter((each): each is [string, string] => typeof each[1] === "string"));
}

// What the whole server refuses for now, before a room is asked for: busy as it stops or starts, near its memory's limit, asked too often.
const forNow = new Set(["server_busy", "memory_pressure", "memory_sensor_unavailable", "rate_limited"]);

/**
 * Why a room's ticket wasn't given, by its code: what the server refuses for
 * now is a room that couldn't be opened just then (room_failed), which every
 * screen module tries again, those of apps installed long ago too. By its own
 * name they take the room for closed for good.
 */
export const unopened = (code: unknown): unknown => typeof code === "string" && forNow.has(code) ? "room_failed" : code;

/** Why a room's shared document isn't saved, or takes no more, by the server's names for it, in `language`. */
export function docSays(language: string): Record<string, string> {
  const say = (code: string) => refusal(language, code).message;
  return { size: say("room_doc_full"), disk_low: say("disk_low"), failed: say("room_doc_unsaved"), gone: say("room_renewed") };
}
