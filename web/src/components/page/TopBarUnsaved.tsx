import { useTranslation } from "react-i18next";

import { InfoFillIcon } from "@/icons/leafen";
import type { OfflinePill } from "@/lib/offlinePill";
import { useSecondsLeft } from "@/lib/useUnsavedStage";

import styles from "./TopBarUnsaved.module.css";

/**
 * Changes made here that the server hasn't taken yet, though it answers
 * everything else (lib/useUnsavedStage.ts), said where "오프라인" stands:
 * a ring going round and "저장 중…" in the faint color of the edited time
 * beside it, and once they have waited a minute, in red, that they aren't
 * saved yet and when they go again. The tip says how many are kept here;
 * pressed, they go now, as "오프라인" pressed tries the connection.
 */
export function TopBarUnsaved({ pill }: { pill: OfflinePill & { unsaved: NonNullable<OfflinePill["unsaved"]> } }) {
  const { t } = useTranslation("syncStatusBadge");
  const { late } = pill.unsaved;
  return (
    <button type="button" className={late ? `${styles.unsaved} ${styles.late}` : styles.unsaved} data-topbar-unsaved={late ? "late" : "saving"}
      data-icon-tip={t("unsavedMark.tip", { count: pill.pending })} data-tip-wrap data-tip-keys={t("unsavedMark.retryHint")}
      aria-busy={pill.retrying || undefined} disabled={pill.retrying} onClick={pill.retry}>
      {late ? <LateWords dueIn={pill.unsaved.dueIn} going={pill.retrying} /> : <><span className={styles.ring} aria-hidden="true" />{t("unsavedMark.saving")}</>}
    </button>
  );
}

function LateWords({ dueIn, going }: { dueIn: () => number | null; going: boolean }) {
  const { t } = useTranslation("syncStatusBadge");
  const left = useSecondsLeft(dueIn);
  return <>{left > 0 && !going ? t("unsavedMark.lateIn", { count: left }) : t("unsavedMark.lateNow")}<InfoFillIcon size="small" aria-hidden="true" /></>;
}
