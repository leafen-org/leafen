import type { MouseEvent } from "react";
import { personDeactivated } from "@/lib/peopleDirectory";
import { openPersonProfile } from "@/lib/peopleProfiles";

/**
 * A person named in a comment pressed: their profile, as their mention in the
 * page's text opens it (textBlockMentionClicks.ts) — in the peek the
 * discussion's page (`pageId`) is in, its card drawn over the page or not, and
 * in a new tab with Cmd or Ctrl. The press goes no further: a resting card
 * stays closed, a listed discussion where it is. One deactivated, not known
 * here or without a profile opens nothing, and the press is what it was on
 * the card. Gives whether a profile opened.
 */
export function openCommentPerson(event: MouseEvent<HTMLElement>, pageId: string | undefined): boolean {
  const name = (event.target as HTMLElement).closest<HTMLElement>('[data-mention="person"][data-user-id]');
  const userId = name?.dataset.userId;
  if (event.button !== 0 || !name || !userId || !event.currentTarget.contains(name)) return false;
  if (personDeactivated(userId) || !openPersonProfile(userId, event.metaKey || event.ctrlKey, name, pageId)) return false;
  event.preventDefault();
  event.stopPropagation();
  return true;
}
