// What an address shows once its item was deleted forever, to someone who
// saw it: a file's says the file isn't there and points to the drive; a
// folder's is the server's plain page that it found nothing.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect } from "react";
import { t } from "../i18n";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import "./gone.css";

export function Gone({ folder = false }: { folder?: boolean }) {
  useEffect(() => {
    document.title = t(folder ? "gone.folderTab" : "gone.tab");
  }, [folder]);
  const mark = <img src={serviceIconUrl("drive", 36)} srcSet={serviceIconSrcSet("drive", 36)} alt={t("app.name")} width={35} height={35} />;
  const home = `${window.location.host}/drive`;
  if (folder) {
    return (
      <main className="gone-page plain light-parts">
        <a href="/drive/">{mark}</a>
        <p><b>404.</b> <ins>{t("gone.folderTitle")}</ins></p>
        <p><ins>{t("gone.folderBody")}</ins></p>
      </main>
    );
  }
  return (
    <main className="gone-page light-parts">
      <a className="gone-mark" href="/drive/">{mark}</a>
      <div className="gone-body">
        <p className="gone-title">{t("gone.title")}</p>
        <p>{t("gone.body")}</p>
        <div className="gone-box">
          <p><strong>{t("gone.useDrive")}</strong></p>
          <p>{t("gone.useDriveBody")}</p>
          <p>{sentencePlaces({ address: <a href="/drive/">{home}</a> }, (at) => t("gone.filesAt", at))}</p>
        </div>
      </div>
    </main>
  );
}
