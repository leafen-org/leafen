import type { TFunction } from "i18next";
import { pushRoute } from "@/lib/router";

/**
 * Whether words an app gives as a path stay under its own: none that climb
 * out of it by "..", plain or as "%2e%2e", into another app's address or
 * another of Leafen's screens.
 */
export const staysInApp = (words: string) => new URL(`/in/app/${words}`, "http://app.invalid").pathname.startsWith("/in/app/");

/** A page plugin's screen at a place its action named, a path under its own; at its first where the words are no such path. */
export function pluginAddress(slug: string, open: string): string {
  const words = open.replace(/^\/+/u, ""), path = words.split(/[?#]/u, 1)[0];
  const place = !path.includes("//") && !/^[a-z][a-z0-9+.-]*:/iu.test(path) && staysInApp(words);
  return `/apps/${slug}${place && words ? `/${words}` : ""}`;
}

/** The most bytes a place's words take in an installed app (internal/platform/notices.go maxNoticeOpen). */
const PLACE_BYTES = 200;

/** An installed app's page at a place its action named, in the app's own words, which its address carries as words alone; at its first where they are too long for one. */
export const installedAppAddress = (slug: string, open: string) =>
  `/a/${slug}/${new TextEncoder().encode(open).length <= PLACE_BYTES ? `?open=${encodeURIComponent(open)}` : ""}`;

/**
 * Goes on in the app, where an action run from a menu's line names a place in
 * its screen ("open" in its output): what it leaves to finish there — a
 * request the line started, which still needs its approver. A "finished"
 * notice beside an Open button read as done: the requests stayed drafts and
 * their approvers never heard of them. Whatever the words, `address` makes
 * them a place of that app and of nowhere else. One who moved elsewhere while
 * it ran stays there, told where it goes on.
 *
 * False for an action that names none: it did all of it.
 */
export function goesOnInApp({ output, address, chosenAt, name, app, t, notice, buttons = true }: {
  output: unknown;
  address(open: string): string;
  /** The address the person chose the line at. */
  chosenAt: string;
  /** The line's name, and its app's, as the person read them. */
  name: string;
  app: string;
  t: TFunction;
  notice(message: string, tone: "default" | "success" | "error", open?: { label: string; onClick(): void }): void;
  /** Whether the notice can carry a button. */
  buttons?: boolean;
}): boolean {
  const open = (output as { open?: unknown } | null | undefined)?.open;
  if (typeof open !== "string" || !open) return false;
  const go = () => pushRoute(address(open));
  if (window.location.href === chosenAt) go();
  else notice(t("appPlace.actionGoesOn", { name, app }), "default", buttons ? { label: t("appPeople.open"), onClick: go } : undefined);
  return true;
}
