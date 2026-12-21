// What the admin pages ask is asked of the workspace they are of (team_id),
// as Slack's workspace admin pages, opened at that workspace's own address,
// are of it alone; the organization's pages ask of all of it. A call that
// names a workspace of its own keeps it. The pages import their calls from
// here, not from ../api, ../act or ../useEvery.
import { act as actHere, acted as actedHere, sayCant, sayDone, sayWhy } from "../act";
import { callMethod as callHere, callProven as provenHere, cursorOf, list, nextCursor, type Answered, type Contracted, type SlackAnswer } from "../api";
import { useEvery as everyHere } from "../useEvery";
import type { Read } from "../useRead";

export { cursorOf, list, nextCursor, sayCant, sayDone, sayWhy };

// The workspace the open pages are of, "" for the organization's.
let place = "";

/** Says which workspace the open pages are of ("" the organization's). */
export function pagesOf(team: string): void {
  place = team;
}

function about<Args extends Record<string, string> | FormData>(args: Args): Args {
  if (!place) return args;
  if (args instanceof FormData) {
    if (!args.has("team_id")) args.append("team_id", place);
    return args;
  }
  return ("team_id" in args ? args : { team_id: place, ...args }) as Args;
}

export function callMethod<Method extends keyof Contracted>(method: Method, args?: Record<string, string> | FormData): Promise<Answered<Contracted[Method]>>;
export function callMethod(method: string, args?: Record<string, string> | FormData): Promise<SlackAnswer>;
export function callMethod(method: string, args: Record<string, string> | FormData = {}): Promise<SlackAnswer> {
  return callHere(method, about(args));
}

export function callProven(method: string, args: Record<string, string>, proof: string): Promise<SlackAnswer> {
  return provenHere(method, about(args), proof);
}

export function act(method: string, args: Record<string, string> | FormData = {}, putBack?: () => void): Promise<boolean> {
  return actHere(method, about(args), putBack);
}

export function acted<Method extends keyof Contracted>(method: Method, args?: Record<string, string> | FormData, putBack?: () => void): Promise<Answered<Contracted[Method]>>;
export function acted(method: string, args?: Record<string, string> | FormData, putBack?: () => void): Promise<SlackAnswer>;
export function acted(method: string, args: Record<string, string> | FormData = {}, putBack?: () => void): Promise<SlackAnswer> {
  return actedHere(method, about(args), putBack);
}

export function useEvery<T>(method: string, field: string, args: Record<string, string> = {}): Read<T> {
  return everyHere<T>(method, field, about(args));
}
