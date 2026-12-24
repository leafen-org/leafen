import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { administratorErrorCodes } from "@/administratorWire.generated";
import { LeafenApiError } from "@/apiTransport";
import type { AppCatalogBrowse, AppCatalogSource } from "@/appPlatformWire.generated";
import { checkAppUpdates } from "@/components/admin/administratorAppsApi";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { displayDateTime } from "@/lib/displayDate";
import { relativeAgoLabel } from "@/lib/relativeTime";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import css from "./ManageApps.module.css";
import { listed } from "@/lib/sentenceGap";

/** How old the lists' last reading is before opening "앱 관리" has them read again, behind it. */
const STALE = 60 * 60 * 1_000;

type State = { kind: "idle" | "checking" } | { kind: "checked"; apps: number; plugins: number } | { kind: "failed"; why: string };

/** The newer versions left once the apps that update themselves did: of the apps, and of the page plugins, which have rows of their own under them. */
function newerLeft(browse: AppCatalogBrowse) {
  const newer = browse.apps.filter((entry) => entry.installedChange === "update" && !entry.revoked && entry.fits);
  const apps = newer.filter((entry) => entry.kind === "service-app").length;
  return { apps, plugins: newer.length - apps };
}

/**
 * The head of "앱 관리"'s lists: when the lists of apps were last read,
 * whether apps update themselves, with the way to that switch, and
 * "업데이트 확인", which reads the lists again now — the apps that update
 * themselves do so meanwhile — and says what waits for a press, that
 * nothing is newer, or why it couldn't look. Opened over an hour after the last reading it looks once by
 * itself, with nothing said and nothing waiting for it.
 */
export function AppUpdatesCheck({ session, sources, autoUpdateOff, known, onChecked, onPolicies }: {
  session: Session;
  sources: readonly AppCatalogSource[];
  autoUpdateOff: boolean;
  /** The lists' state has come in. */
  known: boolean;
  onChecked(browse: AppCatalogBrowse): void;
  /** Goes to the switch. */
  onPolicies(): void;
}) {
  const { t } = useTranslation(["desktopLanding", "serverConsole"]);
  const [state, setState] = useState<State>({ kind: "idle" });
  const looked = useRef(false);
  const lists = sources.filter((source) => source.source === "url");
  const readAt = lists.length ? Math.min(...lists.map((source) => source.fetchedAt)) : 0;

  async function check(byItself = false) {
    if (state.kind === "checking") return;
    setState({ kind: "checking" });
    try {
      const browse = await checkAppUpdates(session);
      onChecked(browse);
      // The versions installed meanwhile are the lists' of installed apps to read.
      announceAppsChanged();
      setState(byItself ? { kind: "idle" } : { kind: "checked", ...newerLeft(browse) });
    } catch (failure) {
      const off = failure instanceof LeafenApiError && failure.code === administratorErrorCodes.outwardConnectionsOff;
      setState(byItself ? { kind: "idle" } : { kind: "failed", why: off ? t("manageApps.checkOutwardOff") : userErrorText(failure, t("manageApps.checkFailed")) });
    }
  }

  useEffect(() => {
    if (!known || looked.current || !lists.length) return;
    looked.current = true;
    if (Date.now() - readAt > STALE) void check(true);
    // Once as it opens, with the lists as they first came.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [known, lists.length]);

  if (!lists.length) return null;
  const unread = lists.filter((source) => source.lastError || !source.fetchedAt);
  const checking = state.kind === "checking";
  const left = state.kind !== "checked" ? [] : [...(state.apps ? [t("manageApps.newerApps", { count: state.apps })] : []),
    ...(state.plugins ? [t("manageApps.newerPlugins", { count: state.plugins })] : [])];
  return (
    <div className={css.check} data-manage-updates-check={state.kind}>
      <div className={css.checkWords}>
        <span role="status">
          {state.kind === "checked" && (left.length || !unread.length)
            ? <><b>{left.length ? t("manageApps.newerLeft", { what: listed(left) }) : t("manageApps.upToDate")}</b>{" · "}</> : null}
          <span title={readAt ? displayDateTime(readAt) : undefined} data-manage-updates-read={readAt || ""}>
            {readAt ? t("manageApps.lastChecked", { time: relativeAgoLabel(new Date(readAt).toISOString()) }) : t("manageApps.neverChecked")}
          </span>
        </span>
        <button type="button" className={css.checkPolicy} onClick={onPolicies} data-manage-auto-update={autoUpdateOff ? "off" : "on"}>
          {t(autoUpdateOff ? "manageApps.autoUpdateOff" : "manageApps.autoUpdateOn")}
        </button>
        {state.kind === "failed" ? <span className={css.checkFailed} role="alert" data-manage-updates-failed="">{state.why}</span>
          : unread.map((source) => (
            <span key={source.id} className={css.checkFailed} role="alert" data-manage-updates-unread={source.id}>
              {source.fetchedAt ? t("serverConsole:apps.market.unread.stale", { name: source.name, date: displayDateTime(source.fetchedAt) })
                : t("serverConsole:apps.market.unread.never", { name: source.name })}
              {source.lastError ? <span className={css.checkWhy} lang="en" dir="ltr">{source.lastError.replace(/^LEAFEN_[A-Z_]+: /u, "")}</span> : null}
            </span>
          ))}
      </div>
      <button type="button" className={css.button} aria-disabled={checking || undefined} aria-busy={checking || undefined} onClick={() => void check()}
        data-manage-updates-look="">{t(checking ? "manageApps.checking" : "manageApps.check")}</button>
    </div>
  );
}
