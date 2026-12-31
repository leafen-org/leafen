import { useTranslation } from "react-i18next";
import { RestoreIcon } from "@/icons/leafen";
import { PAGE_HISTORY_COMMENTED, type PageHistoryGroup } from "@/lib/pageHistoryGroups";
import type { PageHistoryRestoreResponse, PageHistoryRevertResponse, PageHistoryVersion } from "@/pageHistoryWire.generated";
import { joinSentences } from "@/lib/sentenceGap";
import styles from "./UpdatesPanelHistory.module.css";

/**
 * "Undo 〈connection〉 changes" beside "Start restore", for an entry holding
 * changes made through a connection — an agent's key or an app. It opens the
 * revert's window (PageHistoryRevertPanel) on the entry's earliest change
 * through it.
 */
export function PageHistoryRevertButtons({ group, versions, disabled, actorLabel, onAsk }: {
  group: PageHistoryGroup | undefined;
  actorLabel: (actorId: string) => string;
  versions: readonly PageHistoryVersion[];
  disabled: boolean;
  onAsk: (asked: { versionId: string; connection: string; through: number }) => void;
}) {
  const { t } = useTranslation("updatesPanel");
  if (!group) return null;
  const authors = group.authors.filter((author) => author.connectionName);
  return (
    <>
      {authors.map((author) => {
        // The entry's changes through the connection, undone from the
        // earliest. The version that made the page made the page itself,
        // which stays: an entry of only that has no button, nor has one of only
        // a discussion it started, which changed nothing.
        const own = versions.filter((version) => group.versionIds.includes(version.id) && version.source !== "baseline" && version.source !== PAGE_HISTORY_COMMENTED
          && version.actorId === author.actorId && version.connectionName === author.connectionName);
        const from = own.at(-1);
        if (!from) return null;
        return (
          <button key={`${author.actorId}:${author.connectionName}`} type="button" className={styles.historyStartRestore}
            disabled={disabled} aria-haspopup="dialog" data-page-history-revert={author.connectionName}
            title={t("versions.revertConnectionHint", { connection: author.connectionName })}
            onClick={() => onAsk({ versionId: from.id, connection: author.connectionName, through: Math.max(...own.map(({ createdAt }) => createdAt)) })}>
            <RestoreIcon size="small" aria-hidden="true" />
            {authors.filter((other) => other.connectionName === author.connectionName).length > 1
              ? t("versions.revertConnectionBy", { name: actorLabel(author.actorId), connection: author.connectionName })
              : t("versions.revertConnection", { connection: author.connectionName })}
          </button>
        );
      })}
    </>
  );
}

/** How many things a revert undid, counted as its window counts them: a row's values each, and not the row. */
function pageHistoryRevertUndone({ counts }: PageHistoryRevertResponse) {
  return counts.values + counts.fields + counts.blocksChanged + counts.blocksRemoved + counts.blocksReturned + counts.rowsRemoved + counts.rowsReturned;
}

/**
 * What a revert did, in a line: how many it undid and how many stayed, each
 * count grouped as its language writes one ("1,240개", countText). An app's
 * changes are named as the app's ("현장 기록 앱이 바꾼 내용"), as its run
 * history window names what it did; others as the connection's.
 */
export function pageHistoryRevertStatus(
  t: (key: string, options?: Record<string, unknown>) => string,
  result: PageHistoryRevertResponse,
  connection: string,
  by: "connection" | "app" = "connection",
) {
  if (result.reverted === 0 && result.kept.length === 0) return t("updatesPanel:versions.revertNothing");
  return [
    ...(result.reverted ? [by === "app"
      ? t("updatesPanel:versions.revertedApp", { count: pageHistoryRevertUndone(result), app: connection })
      : t("updatesPanel:versions.revertedConnection", { count: pageHistoryRevertUndone(result), connection })] : []),
    pageHistoryRevertKept(t, result),
  ].filter(Boolean).join(". ");
}

/** How many things a revert or a restore leaves for each reason: changed since, closed to the person's changes, held by another operation, and pages and databases themselves. */
export function pageHistoryRevertStays(kept: PageHistoryRevertResponse["kept"]) {
  const later = kept.filter(({ reason }) => reason === "changedLater" || reason === "holdsLaterBlocks").length;
  const notAllowed = kept.filter(({ reason }) => reason === "notAllowed").length;
  const held = kept.filter(({ reason }) => reason === "held").length;
  return { later, notAllowed, held, own: kept.length - later - notAllowed - held };
}

/** What a revert or a restore left as it is, in a line, or "" for nothing. */
export function pageHistoryRevertKept(
  t: (key: string, options?: Record<string, unknown>) => string, { kept }: Pick<PageHistoryRevertResponse, "kept">,
) {
  const { later, notAllowed, held, own } = pageHistoryRevertStays(kept);
  return [
    ...(later ? [t("updatesPanel:versions.revertKept", { count: later })] : []),
    ...(notAllowed ? [t("updatesPanel:versions.revertKeptNotAllowed", { count: notAllowed })] : []),
    ...(held ? [t("updatesPanel:versions.restoreKeptHeld", { count: held })] : []),
    ...(own ? [t("updatesPanel:versions.revertKeptStructure", { count: own })] : []),
  ].join(". ");
}

/**
 * What a restore left: the sub-pages the version held that have moved elsewhere since, out of the page, and what stays
 * as it is, closed to the person's changes, in a revert's words. "" for nothing.
 */
export function pageRestoreLeftWords(
  t: (key: string, options?: Record<string, unknown>) => string, { movedSubPages = [], kept = [] }: Pick<PageHistoryRestoreResponse, "movedSubPages" | "kept">,
) {
  return joinSentences([
    movedSubPages.length > 0 && t("updatesPanel:versions.restoredMovedSubPages", { count: movedSubPages.length }),
    pageHistoryRevertKept(t, { kept }),
  ]);
}
