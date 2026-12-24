// How much storage is used, as the console shows it: of everything, a bar
// parted between people's files, the shared drives' and the apps'; of one person, what
// they take, against their limit where they have one and where that is set.
import { formatNumber, t } from "../i18n";
import type { StorageUse } from "../storageWire.generated";
import type { UserStorage } from "./adminApi";
import { shownBytes } from "./useAdmin";

/** What all files take, people's, the shared drives' and the apps', which the server counts beside the two. */
export function StorageTotal({ total }: { total: StorageUse }) {
  const apps = total.appBytes ?? 0, all = total.usageBytes + apps;
  const share = (bytes: number) => `${all ? (bytes / all) * 100 : 0}%`;
  return (
    <div className="ac-used">
      <p><strong>{shownBytes(all)}</strong> {t("admin.storage.usedWord")}</p>
      <div className="ac-meter parts">
        <span style={{ width: share(total.userBytes) }} /><span style={{ width: share(total.sharedDriveBytes) }} />
        {apps > 0 && <span style={{ width: share(apps) }} />}
      </div>
      <p className="ac-legend">
        <span>{t("admin.storage.ofPeople", { used: shownBytes(total.userBytes) })}</span>
        <span>{t("admin.storage.ofDrives", { used: shownBytes(total.sharedDriveBytes) })}</span>
        {apps > 0 && <span>{t("admin.storage.ofApps", { used: shownBytes(apps) })}</span>}
      </p>
    </div>
  );
}

export function StorageUsed({ usage, from }: { usage: UserStorage; from?: string }) {
  const { limitBytes: limit } = usage;
  const share = limit === undefined ? 0 : limit > 0 ? Math.min(1, usage.usageBytes / limit) : 1;
  return (
    <>
      <dl className="ac-sums">
        <div><dt>{t("admin.storage.total")}</dt><dd>{shownBytes(usage.usageBytes)}</dd></div>
        <div><dt>{t("admin.storage.owned")}</dt><dd>{formatNumber(usage.itemCount)}</dd></div>
        <div>
          <dt>{t("admin.storage.user")}</dt><dd>{limit === undefined ? t("admin.off") : shownBytes(limit)}</dd>
          <dd className="muted small">{from === undefined ? t("admin.fromDefault") : t("admin.inheritedOf", { name: from })}</dd>
        </div>
      </dl>
      {limit !== undefined && (
        <div className={`ac-meter${share >= 1 ? " over" : ""}`} role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(share * 100)} aria-label={t("admin.section.storage")}>
          <span style={{ width: `${share * 100}%` }} />
        </div>
      )}
    </>
  );
}

/** A limit, with a word beside one that is nearly or wholly used. */
export function Limit({ usage, limit }: { usage: number; limit?: number }) {
  if (limit === undefined) return <span className="muted">{t("admin.drive.noLimit")}</span>;
  const near = usage >= limit ? "admin.storage.full" : usage >= limit * 0.8 ? "admin.storage.near" : null;
  return <>{shownBytes(limit)}{near && <span className="error-text"> · {t(near)}</span>}</>;
}
