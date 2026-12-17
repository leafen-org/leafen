// The word over My Drive to someone whose files nearly fill the storage their
// organization gives them, or fill it, as the original's: with where to make
// room.
import { formatSize } from "../format";
import { t } from "../i18n";
import { go } from "../router";
import { useDrive } from "../state";

/** The share of the limit from which storage is low. */
const low = 0.9;

export function StorageBand() {
  const { usage, limit } = useDrive().about.storageQuota;
  if (limit === undefined || Number(usage) < Number(limit) * low) return null;
  const full = Number(usage) >= Number(limit);
  return (
    <div className={`storage-band${full ? " full" : ""}`} role="status">
      <span>
        <strong>{t(full ? "storage.full" : "storage.low")}</strong>{" "}
        {t(full ? "storage.fullBody" : "storage.lowBody", { used: formatSize(usage), limit: formatSize(limit) })}
      </span>
      <button className="text-button" onClick={() => go("/drive/storage")}>{t("storage.free")}</button>
    </div>
  );
}
