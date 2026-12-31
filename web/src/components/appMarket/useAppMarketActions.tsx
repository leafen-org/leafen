import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { AppInstallFlow } from "@/components/admin/AppInstallFlow";
import { installedLine } from "@/components/admin/appInstallWords";
import { isPlatformPackage } from "@/components/admin/platformPackageFile";
import { usePlatformAppInstall } from "@/components/admin/usePlatformAppInstall";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Session } from "@/types";
import type { MarketAction, MarketApp } from "./appMarketModel";
import { AppMarketGitHub } from "./AppMarketGitHub";

// A page plugin being installed: one a catalog lists, one from its package's file, or one in a GitHub release.
type Installing = { app?: MarketApp; file?: File; github?: string };

/**
 * What the market's buttons do, and the windows they open over it: the
 * server's administrator installs or updates an app — an app on the app
 * platform through the platform's review (usePlatformAppInstall), a page
 * plugin through its package's review (AppInstallFlow) — or either kind from
 * its package's file or a GitHub release (`github`, its address asked in
 * AppMarketGitHub); "열기" opens an app they may use (`open`,
 * given the app's key in the list).
 */
export function useAppMarketActions(session: Session, open: (path: string, key: string) => void, chooseFileAgain: () => void, plugins: boolean) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const toast = useOptionalProductToast();
  const [installing, setInstalling] = useState<Installing | null>(null);
  const [askingGitHub, setAskingGitHub] = useState(false);
  const platform = usePlatformAppInstall(session, {
    installed: (_slug, name, version, change) => toast?.notify(t(installedLine(change), { name, version }), "success"),
  });

  function press(app: MarketApp, action: MarketAction) {
    if (action === "open" && app.openPath) open(app.openPath, app.key);
    else if ((action === "install" || action === "update" || action === "downgrade") && app.entry) {
      if (app.entry.kind === "service-app") platform.fromCatalog(app.entry);
      else setInstalling({ app });
    }
  }

  /** A package's file, either kind's: the platform reads its own, a page plugin's is reviewed. */
  async function fromFile(file: File) {
    if (await isPlatformPackage(file).catch(() => false)) platform.fromFile(file, chooseFileAgain);
    else setInstalling({ file });
  }

  // A release's address: the platform reads an app on the app platform; a page plugin's release is read as a page plugin.
  function fromGitHub(address: string) {
    platform.fromGitHub({ address }, { name: address, read: () => setAskingGitHub(false), otherKind: () => setInstalling({ github: address }) });
  }

  const dialogs: ReactNode = (
    <>
      {platform.dialog}
      {askingGitHub ? <AppMarketGitHub plugin={plugins} onRead={fromGitHub} onClose={() => setAskingGitHub(false)} /> : null}
      {installing && (installing.app?.entry || installing.file || installing.github) ? (
        <AppInstallFlow session={session} catalogId={installing.app?.catalogId ?? ""} appId={installing.app?.id ?? ""} file={installing.file}
          github={installing.github} onRead={() => setAskingGitHub(false)}
          name={installing.app?.entry?.name} version={installing.app?.version}
          onChooseAgain={installing.file ? () => { setInstalling(null); chooseFileAgain(); } : undefined}
          onInstalled={({ name, version, slug, change }) => {
            setInstalling(null);
            announceAppsChanged();
            toast?.notify(t(installedLine(change), { context: "plugin", name, version }), "success",
              { label: t("apps.openApp"), onClick: () => open(`/apps/${slug}`, slug) });
          }}
          onClose={() => setInstalling(null)} />
      ) : null}
    </>
  );
  return { press, fromFile, askGitHub: () => setAskingGitHub(true), dialogs };
}
