import { useTranslation } from "react-i18next";
import { EmptyLineReadFailed, ListNotice } from "./SettingsRowNotice";
import type { WindowsReadFailure } from "./useReadWindows";

/**
 * What a members table says of a read that failed (useReadWindows), with a
 * way to read again: over its rows that they are only those in hand, or from
 * before a change; `after` the last one that the next couldn't be read.
 */
export function WindowsReadNotice({ failure, onRetry, after = false }: { failure: WindowsReadFailure | null; onRetry(): void; after?: boolean }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  if (!failure || (failure === "more") !== after) return null;
  if (after) return <EmptyLineReadFailed onRetry={onRetry} data-windows-read-failed={failure}>{t("groupMembersMoreFailed")}</EmptyLineReadFailed>;
  return (
    <ListNotice role="alert" onRetry={onRetry} data-windows-read-failed={failure}>
      {t(failure === "search" ? "membersReadPartly" : "groupMembersRereadFailed")}
    </ListNotice>
  );
}
