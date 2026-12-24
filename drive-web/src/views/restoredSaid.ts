// What came of files going back to a time: how many did, and how many stayed as
// they were and why.
import type { VersionRestored } from "../versionsWire.generated";
import { sentences, t } from "../i18n";

export function restoredSaid({ restored, locked, refused, full }: VersionRestored): string {
  return sentences([
    t("rewind.done", { count: restored }), locked > 0 && t("rewind.locked", { count: locked }),
    full > 0 && t("rewind.full", { count: full }), refused > full && t("rewind.refused", { count: refused - full }),
  ]);
}
