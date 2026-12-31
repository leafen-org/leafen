import type { TFunction } from "i18next";

/**
 * What an administrator opens may send what an app sees further than the
 * people who let it were told. Each is asked again, and until they answer the
 * app does nothing for them on its own: how many are is said where it is
 * opened, before the press, and nothing where no one is
 * (internal/platform/asks_again.go). Who they are is never told.
 */
export type PlatformAskedAgain = {
  people: number;
  /** What asks them: any one of these, each the boxes of the review that are ticked together; none where the install does whatever is ticked. */
  by: string[][];
};

/** What the press is called, as the line begins with it. */
type Lead = "on" | "off" | "let" | "install";

/** The line that says so; undefined for no one, and from a server that doesn't count them. */
export const asksAgainText = (lead: Lead, people: number | undefined, t: TFunction<"serverConsole">) =>
  people ? t(`apps.platform.asksAgain.${lead}`, { count: people }) : undefined;

/** How many an install asks again with these boxes of its review ticked. */
export const askedAgainBy = (groups: readonly PlatformAskedAgain[], ticked: ReadonlySet<string>) =>
  groups.filter((group) => group.by.some((boxes) => boxes.every((box) => ticked.has(box)))).reduce((sum, group) => sum + group.people, 0);
