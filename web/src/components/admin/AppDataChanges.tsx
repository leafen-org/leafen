import { useTranslation } from "react-i18next";
import type { AppDataChange } from "@/appPlatformWire.generated";
import styles from "./AdministratorApps.module.css";
import { listed } from "@/lib/sentenceGap";

/**
 * What an update changes in the app's data (docs/app-platform.md 6): what it
 * adds, or brings back with what was written there, the columns it adds,
 * brings back, converts or drops, what goes to the trash, and
 * settings it leaves as people may have changed them. A line only the
 * organizations an earlier update didn't finish in get says so. Each line
 * has the review's one grey dot, with no risk colors (the calm review of
 * 2026-11-05); what goes to the trash comes first, as the server sorts it,
 * and waits for the administrator's check.
 */
export function AppDataChanges({ changes, accepted, busy, onAccept }: {
  changes: AppDataChange[];
  accepted: boolean;
  busy: boolean;
  onAccept: (accepted: boolean) => void;
}) {
  const { t } = useTranslation("serverConsole");
  if (!changes.length) return null;
  const line = (change: AppDataChange) => change.behind ? t("apps.data.behind", { line: what(change) }) : what(change);
  const what = (change: AppDataChange) => {
    switch (change.kind) {
      case "add":
        return t(change.returns ? "apps.data.returns" : "apps.data.add", { name: change.name });
      case "remove":
        return t("apps.data.remove", { name: change.name });
      case "kept":
        return t("apps.data.kept", { name: change.name });
      case "left":
        return t(change.rows ? "apps.data.leftRows" : "apps.data.left", { name: change.name });
    }
    const named = (names: string[]) => listed(names.map((name) => t("apps.data.named", { name })));
    // Added in one organization, a column may come back in another that still has what was written in it.
    const returned = change.returned ?? [];
    const some = returned.filter((name) => change.added.includes(name));
    const added = change.added.filter((name) => !some.includes(name));
    const back = returned.filter((name) => !some.includes(name));
    const parts = [
      back.length ? t("apps.data.columnsReturned", { names: named(back) }) : "",
      some.length ? t("apps.data.columnsReturnedSome", { names: named(some) }) : "",
      added.length ? t("apps.data.columnsAdded", { names: named(added) }) : "",
      change.there?.length ? t("apps.data.columnsThere", { names: named(change.there) }) : "",
      change.converted.length ? t("apps.data.columnsConverted", { names: named(change.converted) }) : "",
      change.removed.length ? t("apps.data.columnsRemoved", { names: named(change.removed) }) : "",
    ].filter(Boolean);
    return `${change.name}: ${parts.join(" · ")}`;
  };
  return (
    <>
      <div className={styles.permissionsTitle}>{t("apps.data.title")}</div>
      <ul className={styles.permissions} data-app-data-changes>
        {changes.map((change, index) => (
          <li key={`${index}:${change.key}`} data-app-data-behind={change.behind ? "" : undefined} data-app-data-change={change.kind}>{line(change)}</li>
        ))}
      </ul>
      {changes.some((change) => change.destructive) ? (
        <label className={styles.acknowledge}>
          <input type="checkbox" checked={accepted} disabled={busy} data-app-data-accept onChange={(event) => onAccept(event.target.checked)} />
          {/* A column goes to its database's Deleted properties, a database or a page to Trash. */}
          {[changes.some((change) => change.removed.length) ? t("apps.data.goneColumns") : "", changes.some((change) => change.kind === "remove") ? t("apps.data.goneTrash") : "",
            t("apps.data.accept")].filter(Boolean).join(" ")}
        </label>
      ) : null}
    </>
  );
}
