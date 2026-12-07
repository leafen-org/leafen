import type { DatabaseRowNotificationLevel } from "@/notificationSettingsApi";

/** What a page's "알림 받기" offers where its preference names no levels: its comments, all or replies and @mentions. */
export const PAGE_NOTIFY_LEVELS: readonly DatabaseRowNotificationLevel[] = ["all_comments", "replies_and_mentions"];

/** A level's name in the rowMenu catalog: the row menu's "알림 받기", the discussions' bell and the inbox's page settings say it so. */
export function notifyLevelLabelKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:notify.allUpdates" : level === "all_comments" ? "rowMenu:notify.allComments"
    : level === "important_updates" ? "rowMenu:notify.importantUpdates" : "rowMenu:notify.repliesAndMentions";
}

/** A level said short, at the end of the line "알림 받기" in a page's or a row's ⋯ menu, as Notion's says it (seen
 *  2026-10-30 and 2026-12-05, two tabs: "전체" for all updates, "댓글" for all comments, "멘션" for replies and
 *  @mentions, and a task's "중요" for its important updates). */
export function notifyLevelShortKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:notify.shortAllUpdates" : level === "all_comments" ? "rowMenu:notify.shortAll"
    : level === "important_updates" ? "rowMenu:notify.shortImportant" : "rowMenu:notify.shortMentions";
}

/** What a level hears, under its name where Notion says it — all updates and a task's important updates, in its row
 *  menu and its page's discussions bell alike (seen 2026-12-05). */
export function notifyLevelHintKey(level: DatabaseRowNotificationLevel) {
  return level === "all_updates" ? "rowMenu:notify.allUpdatesHint"
    : level === "important_updates" ? "rowMenu:notify.importantUpdatesHint" : undefined;
}
