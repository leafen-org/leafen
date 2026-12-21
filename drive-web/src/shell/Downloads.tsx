// The download status at the page's foot, as the original's ("Preparing
// download"): a folder, or several items, zipping before the browser takes
// them, stopped from its line; once ready it says how many files it zipped,
// marked done, and one that failed says so and why, until the panel is closed
// or the line taken away. ⌥G then A brings the keyboard here.
import { useState } from "react";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { clearDownloads, removeDownload, useDownloads, type Download } from "../files/downloads";

export function Downloads() {
  const downloads = useDownloads();
  const [small, setSmall] = useState(false);
  if (!downloads.length) return null;
  const zipping = downloads.some((one) => one.state === "zipping");
  const failed = downloads.every((one) => one.state === "failed");
  const title = t(zipping ? "download.title.preparing" : failed ? "download.title.failed" : "download.title.ready");
  return (
    <section className="uploads downloads" aria-label={title} role="dialog">
      <div className="uploads-head">
        <span className="grow">{title}</span>
        <button className="icon-button small on-dark" aria-label={small ? t("upload.maximize") : t("upload.minimize")} onClick={() => setSmall(!small)}>
          <Icon name={small ? "up" : "down"} size={18} />
        </button>
        <button className="icon-button small on-dark" aria-label={t("upload.close")} onClick={clearDownloads}>
          <Icon name="close" size={18} />
        </button>
      </div>
      {!small && (
        <div className="uploads-list">
          {downloads.map((one) => (
            <Line key={one.id} one={one} />
          ))}
        </div>
      )}
    </section>
  );
}

function Line({ one }: { one: Download }) {
  const said = one.state === "failed" ? t("download.failed") : one.state === "ready" ? t("download.zipped", { count: one.files ?? one.items }) : t("download.zipping");
  return (
    <div className={`upload-row download-row ${one.state === "zipping" ? "running" : one.state}`} role="group" aria-label={said}>
      <KindIcon kind="archive" />
      <span className="upload-said">
        <span className="file-name">{said}</span>
        {one.state === "failed" && one.error && <span className="upload-why">{one.error}</span>}
      </span>
      <span className="grow" />
      {one.state === "zipping" ? (
        <button className="icon-button small upload-ring download-ring" aria-label={t("download.cancel")} title={t("download.cancel")} onClick={one.cancel}>
          <Icon name="close" size={14} />
        </button>
      ) : one.state === "ready" ? (
        <span className="download-done" aria-hidden>
          <Icon name="check" size={18} />
        </span>
      ) : (
        <button className="icon-button small" aria-label={t("download.remove")} title={t("download.remove")} onClick={() => removeDownload(one.id)}>
          <Icon name="close" size={18} />
        </button>
      )}
    </div>
  );
}
