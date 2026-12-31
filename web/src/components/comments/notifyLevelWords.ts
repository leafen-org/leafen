import type { DatabaseRowNotificationLevel } from "@/notificationSettingsApi";

/** What a page's "알림 받기" offers where its preference names no levels: its comments, all or replies and @mentions. */
export const PAGE_NOTIFY_LEVELS: readonly DatabaseRowNotificationLevel[] = ["all_comments", "replies_and_mentions"];

/** A level's name in the rowMenu catalog: the row menu's "알림 받기", the discussions' bell and the inbox's page settings say it so. */
export function notifyLevelLabelKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:notify.allUpdates" : level === "all_comments" ? "rowMenu:notify.allComments"
    : level === "important_updates" ? "rowMenu:notify.importantUpdates" : "rowMenu:notify.repliesAndMentions";
}

/** A level said short, at the end of the line "알림 받기" in a page's or a row's ⋯ menu. */
export function notifyLevelShortKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:notify.shortAllUpdates" : level === "all_comments" ? "rowMenu:notify.shortAll"
    : level === "important_updates" ? "rowMenu:notify.shortImportant" : "rowMenu:notify.shortMentions";
}

/** What a level hears, under its name — all updates and a task's important updates, in its row
 * menu and its page's discussions bell alike. */
export function notifyLevelHintKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:notify.allUpdatesHint"
    : level === "important_updates" ? "rowMenu:notify.importantUpdatesHint" : undefined;
}

/** What a page's or a row's ⋯ menu says once a level is chosen there, the menu closed: what it now sends. */
export function notifyLevelChosenKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:toast.subscribedAllUpdates" : level === "all_comments" ? "rowMenu:toast.subscribedAllComments"
    : level === "important_updates" ? "rowMenu:toast.subscribedImportantUpdates" : "rowMenu:toast.subscribedRepliesAndMentions";
}
