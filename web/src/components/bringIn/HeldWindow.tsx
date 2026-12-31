import type { Session } from "@/types";
import { useTranslation } from "react-i18next";
import { BringInFrame } from "./BringInFrame";
import { HeldFoot, HeldSection } from "./HeldSection";
import { stillOff } from "./bringInModel";
import { useHeld } from "./useHeld";
import styles from "./BringIn.module.css";

/** What an import of someone else's brought in off, for one who may edit what it stands in: only that, as the import itself is its importer's to read. */
export function HeldWindow({ session, id, onClose, returnFocus }: { session: Session; id: string; onClose(): void; returnFocus?: HTMLElement | null }) {
  const { t } = useTranslation("bringIn");
  const things = useHeld(session, id);
  const off = stillOff(things.list);
  return (
    <BringInFrame title={t("held.title")} step="held" wide={things.list.length > 0} onClose={onClose} returnFocus={returnFocus} foot={<HeldFoot things={things} off={off} onClose={onClose} />}>
      {things.held || things.unread ? <HeldSection things={things} off={off} title="" /> : <progress className={styles.bar} aria-label={t("held.title")} />}
    </BringInFrame>
  );
}
