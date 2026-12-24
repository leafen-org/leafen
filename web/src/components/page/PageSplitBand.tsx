import { useState } from "react";
import { useTranslation } from "react-i18next";
import { X } from "@/icons/leafen";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import { parseStored, personValue, storePersonValue } from "@/lib/browserStorage";
import { usePageSplits } from "@/lib/pageSplits";
import { undoPlaceSaid } from "@/lib/undoSplitWords";
import type { Session } from "@/types";
import { UndoSplitSides } from "./undoSplitWords";
import styles from "./PageSplitBand.module.css";

// A page a move left its data split on, between two places — one a server
// administrator let go stuck (internal/app/undo_hold_let_go.go), or one of
// blocks the server gave up taking back (block_move_left_split.go) — says so
// to whoever opens it, a guest too, with where the rest stayed, until they
// close it on this browser. The page's own read says it (lib/pageSplits.ts).

const CLOSED = "leafen:v2:split-bands-closed";

function closedBands(userId: string): string[] {
  const stored = parseStored(personValue(CLOSED, { userId }));
  return Array.isArray(stored) ? stored.filter((value): value is string => typeof value === "string") : [];
}

export function PageSplitBand({ session, pageId }: { session: Session; pageId: string }) {
  const { t } = useTranslation(["topBar", "common"]);
  const [closed, setClosed] = useState<string[]>(() => closedBands(session.user.id));
  const note = usePageSplits(session, pageId).find(({ jobId }) => !closed.includes(jobId));
  if (!note) return null;
  const { split, kind, byAdministrator } = note;
  // One the reader can't read has a sentence that says its kind, not a name in this one.
  const { place: other, context } = undoPlaceSaid(t, split.back.kind === "page" && split.back.id === pageId ? split.away : split.back);
  const close = () => {
    const next = [...closed.filter((jobId) => jobId !== note.jobId), note.jobId].slice(-100);
    storePersonValue(CLOSED, JSON.stringify(next), { userId: session.user.id });
    setClosed(next);
  };
  return (
    <div className={styles.band} role="status" data-page-split-band={note.jobId}>
      <WarningIcon size="small" className={styles.icon} aria-hidden="true" />
      <span className={styles.text}>
        {t(kind === "page-workspace-move" ? "topBar:splitBand.workspaceMove"
          : split.copy ? "topBar:splitBand.blockCopyGivenUp"
            : byAdministrator ? "topBar:splitBand.blockMove" : "topBar:splitBand.blockMoveGivenUp", { other, context })}
        <UndoSplitSides split={split} />
      </span>
      <button type="button" className={styles.close} onClick={close} aria-label={t("common:actions.close")} data-page-split-band-close>
        <X size="tiny" aria-hidden="true" />
      </button>
    </div>
  );
}
