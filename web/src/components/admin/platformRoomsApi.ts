import { fetchFromPlatform } from "@/lib/appPlatform";
import type { Session } from "@/types";
import { platformAnswered as answered } from "./platformAnswered";

/** A room an app keeps, by its name, size and times alone: at and changed are moments, and a copy with no day is what stood as the room was taken back to another. */
export type PlatformKeptRoom = { room: string; bytes: number; changed: number; open: boolean; copies: { at: number; day?: string; bytes: number }[] };
export type PlatformKeptRooms = { rooms: PlatformKeptRoom[]; more: boolean; shows: number };

/** An app's kept rooms whose names have the words, the last changed first. */
export async function readPlatformRooms(session: Session, appId: string, words: string, signal?: AbortSignal) {
  return answered<PlatformKeptRooms>(await fetchFromPlatform(`/a/_platform/api/admin/rooms?${new URLSearchParams({ app: appId, words })}`, { signal }, session));
}

/** Takes a room back to one of its copies, what it has now kept as a copy too. */
export async function takePlatformRoomBack(session: Session, appId: string, room: string, copy: number) {
  return answered<{ ok: boolean }>(await fetchFromPlatform("/a/_platform/api/admin/rooms", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, room, copy }),
  }, session));
}
