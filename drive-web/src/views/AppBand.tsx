// What the drive's screens say of an installed app's files, wherever one shows:
// the app's picture, the band over its folders, the way from a search of the
// drive to one among them, and what an address of one shows to someone the app
// didn't give it to.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { appManages, type AppPlace } from "../files/appPlaces";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import type { DecidingApp } from "../refusals";
import { go } from "../router";
import { openPlace } from "../shell/openPlace";
import "./appFiles.css";

/** An app's picture, a folder where it has none any more. */
export function AppMark({ place, size = 24 }: { place: AppPlace; size?: number }) {
  return place.icon ? <img className="app-mark" src={serverPath(place.icon)} alt="" width={size} height={size} /> : <KindIcon kind="folder" size={size} />;
}

/** Where a search among apps' files is. */
export const appSearch = (text: string): string => `/drive/apps?q=${encodeURIComponent(text.trim())}`;

/** Over an app's folder, wherever in it: that the app manages what is here, and the way to it. */
export function AppBand({ place }: { place: AppPlace }) {
  return (
    <div className="banner app-band" role="note">
      <AppMark place={place} size={20} />
      <span className="grow">{appManages(place)}</span>
      {place.manages && !window.location.pathname.startsWith("/drive/trash/") && (
        <button className="text-button" onClick={() => go(`/drive/trash/${place.id}`)}>{t("nav.trash")}</button>
      )}
      {place.path && <button className="text-button" onClick={() => openPlace(place.path ?? "")}>{t("apps.files.open")}</button>}
    </div>
  );
}

/** At the end of a search of the drive, whose lists hold no app's file. */
export function AppsToo({ words }: { words: string }) {
  return (
    <div className="apps-too">
      <button className="text-button" onClick={() => go(appSearch(words))}>
        <Icon name="apps" size={18} /> {t("apps.files.searchToo")}
      </button>
    </div>
  );
}

/** An address of an app's file, to someone who may use the app and wasn't given the file: no one but the app says who sees it. */
export function AppDecides({ app }: { app: DecidingApp }) {
  return (
    <main className="access-page">
      <div className="access-card">
        <h1>{t("apps.files.decidesTitle")}</h1>
        <p>{t("apps.files.decides", { app: app.name })}</p>
        {app.path && <button className="pill-button primary" onClick={() => openPlace(app.path)}>{t("apps.files.open")}</button>}
      </div>
      <div className="empty-art" aria-hidden />
    </main>
  );
}
