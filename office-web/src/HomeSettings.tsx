// The settings window over a kind's home: the language, which is the account's,
// with whether the editors always show right-to-left controls
// (menus/direction.ts), whether the home shows templates to start from,
// Leafen's Hangul files in the menus, whether this device keeps files to open
// offline — which the drive's settings turn on and off, its page keeping them,
// and which no browser does at a plain http address —, and whether the person's
// views are seen on the activity dashboard, which takes at once.
import { useEffect, useState } from "react";
import { ACCOUNT_LANGUAGE_PLACE } from "@leafen/shared-web/commonSignIn";
import { canKeep } from "@leafen/shared-web/offlineKept";
import { showViewHistory, viewHistory } from "./api";
import { t } from "./i18n";
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { inPhoneApp } from "@leafen/shared-web/packagedOrigins";
import { rtlShown, showRtl } from "./menus/direction";
import { languageName } from "./joined";
import type { HomeKind } from "./kinds";

/** Where the guide tells of these settings, for its "Learn more". */
const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#settings";

export function HomeSettings({ kind, language, templates, hangul, offline, onTemplates, onHangul, onClose, onFailed }: {
  kind: HomeKind;
  language: string;
  templates: boolean;
  /** Whether the menus offer Hangul files; undefined until the drive has said. */
  hangul: boolean | undefined;
  /** Whether this device keeps the person's files to open offline. */
  offline: boolean;
  onTemplates: (shown: boolean) => void;
  onHangul: (offered: boolean) => void;
  onClose: () => void;
  onFailed: (error: unknown) => void;
}) {
  const [shown, setShown] = useState(templates);
  const [offered, setOffered] = useState(hangul);
  const [rtl, setRtl] = useState(rtlShown);
  const [views, setViews] = useState<{ shown: boolean; kept: boolean } | null>(null);
  useEffect(() => void viewHistory().then(setViews, () => undefined), []);
  const turnViews = (on: boolean) => {
    if (!views) return;
    setViews({ ...views, shown: on });
    showViewHistory(on).catch((error: unknown) => (setViews(views), onFailed(error)));
  };
  const done = () => {
    if (shown !== templates) onTemplates(shown);
    if (offered !== undefined && offered !== hangul) onHangul(offered);
    if (rtl !== rtlShown()) showRtl(rtl);
    onClose();
  };
  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog settings in-kind" data-kind={kind} role="dialog" aria-modal="true" aria-labelledby="settings-title" onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <h2 id="settings-title">{t("home.settings")}</h2>
        <section>
          <h3>{t("settings.language")}</h3>
          {/* The phone app speaks its device's language: none is chosen there. */}
          {inPhoneApp() ? <span>{languageName(language)}</span> : <a {...ownPlaceLink(ACCOUNT_LANGUAGE_PLACE)}>{languageName(language)}</a>}
          <label className="check-line"><input type="checkbox" checked={rtl} onChange={(event) => setRtl(event.target.checked)} />{t("settings.rtl")}</label>
        </section>
        <section>
          <h3>{t("settings.templates")}</h3>
          <label className="check-line"><input type="checkbox" checked={shown} onChange={(event) => setShown(event.target.checked)} />{t("settings.showTemplates")}</label>
        </section>
        {offered !== undefined && (
          <section>
            <h3>{t("kind.hwp")}</h3>
            <label className="check-line"><input type="checkbox" checked={offered} onChange={(event) => setOffered(event.target.checked)} />{t("settings.hangul")}</label>
          </section>
        )}
        <section>
          <div className="settings-line">
            <h3>{t("settings.offline")}</h3>
            {canKeep() && <a {...ownPlaceLink("/drive/settings")}>{t(offline ? "settings.offlineOn" : "settings.offlineTurn")}</a>}
          </div>
          <p>{t(canKeep() ? "settings.offlineWhat" : "offline.notPossible")}</p>
          <p className="muted">{t("settings.offlineCare")} <a href={guide} target="_blank" rel="noreferrer noopener">{t("settings.learnMore")}</a></p>
        </section>
        {views && (
          <section>
            <h3>{t("settings.dashboard")}</h3>
            <label className="settings-line">
              {t("settings.viewHistory")}
              <input type="checkbox" role="switch" className="switch" checked={views.kept && views.shown} disabled={!views.kept} onChange={(event) => turnViews(event.target.checked)} />
            </label>
            <a href={guide} target="_blank" rel="noreferrer noopener">{t("settings.learnMore")}</a>
            <p className="muted">{t("settings.viewHistoryHere")}</p>
          </section>
        )}
        <div className="dialog-buttons">
          <button className="pill primary" autoFocus onClick={done}>{t("home.ok")}</button>
        </div>
      </div>
    </div>
  );
}
