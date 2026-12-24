import { formatFileSize } from "@/components/database/files";
import { listed } from "@/lib/sentenceGap";
import { seen } from "../../../../shared-web/src/askedWords";
import type { PlatformAskedItem, PlatformAskedLine } from "./platformAskedApi";

type Translate = (key: string, values?: Record<string, unknown>) => string;
const megabytes = (count = 0) => formatFileSize(count * 1024 * 1024);

/**
 * What letting people with no account into an app opens to them beside what
 * they may run — files they put in, mail and outside addresses that come of
 * what they do —, in a sentence for beside the choice that lets them in. ""
 * for nothing.
 */
export function guestAlsoText(lines: readonly PlatformAskedLine[], t: Translate): string {
  const named = (item: PlatformAskedItem) => (item.setting ? t("apps.platform.relayAtSetting", { name: seen(item.setting) }) : seen(item.name ?? item.key));
  const names = lines.flatMap(({ kind, items }) => {
    if (kind === "guestFiles" && items[0]) return [t("apps.platform.guestAlsoFiles", { size: megabytes(items[0].count), total: megabytes(items[0].given) })];
    if (kind === "guestMail") return [t("apps.platform.guestAlsoMail")];
    return kind === "guestReaches" ? [t("apps.platform.guestAlsoReaches", { names: listed(items.map(named)) })] : [];
  });
  return names.length ? t("apps.platform.guestAlso", { names: listed(names) }) : "";
}
