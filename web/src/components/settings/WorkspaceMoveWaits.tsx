import { useTranslation } from "react-i18next";
import { countText } from "@/lib/i18n";
import { labelled } from "@/lib/sentenceGap";
import type { WorkspaceMoveWait } from "@/workspaceMoveApi";

/** What goes on in the workspace that a move waits for, and how far it is (workspace_move_wait.go). */
export function WorkspaceMoveWaits({ waits }: { waits?: WorkspaceMoveWait[] }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  if (!waits?.length) return null;
  return (
    <ul data-workspace-move-waits>
      {waits.map((wait) => {
        const words = t(`move.waits.${wait.kind}`, { count: wait.count });
        return (
          <li key={wait.kind} data-workspace-move-wait={wait.kind}>
            {wait.total ? labelled(words, t("move.waits.progress", { done: countText(wait.done ?? 0), total: countText(wait.total) })) : words}
          </li>
        );
      })}
    </ul>
  );
}
