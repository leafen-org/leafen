import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { appPlatformErrorCodes, type AppPackageReview, type AppPermission, type AppTenancy } from "@/appPlatformWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { appPackageRefusal } from "./appPackageRefusal";
import type { Session } from "@/types";
import { formatFileSize } from "@/components/database/files";
import { appText, fetchCatalogApp, fetchGitHubApp, installAppPackage, listInstalledApps, uploadAppPackage } from "./administratorAppsApi";
import type { AppChange } from "./appInstallWords";
import { AppPackageReviewDialog } from "./AppPackageReviewDialog";
import { AppSecretsDialog } from "./AppSecretsDialog";
import { useAppPackageRead } from "./useAppPackageRead";

/** What was installed: its name, version and address, and what that did to one there (appInstallWords.ts). */
export type InstalledPlugin = { name: string; version: string; slug: string; change?: AppChange };

// What a just-installed app may need from its administrator before it works.
const SETUP_KINDS = ["secret", "outsideSignIn", "webhook", "settingSocket", "personCredential"];

/**
 * Installing one catalog app from where it is listed, or a page plugin's
 * package from its file (`file`) or from a GitHub release (`github`): its
 * review over the page — whom it reaches, every organization's members until
 * an organization turns it off — then what it needs set up, without leaving
 * the page. A release that holds an app on the app platform instead goes to
 * `onOtherKind`.
 */
export function AppInstallFlow({ session, catalogId, appId, file, github, name, version, onChooseAgain, onOtherKind, onRead, onInstalled, onClose }: {
  session: Session;
  catalogId: string;
  appId: string;
  /** A page plugin's package the person chose, read in place of a catalog's. */
  file?: File;
  /** A GitHub release's address, whose page plugin the server fetches in place of a catalog's. */
  github?: string;
  onOtherKind?: () => void;
  /** Its review came. */
  onRead?: () => void;
  /** For a file that couldn't be read: another file chosen. */
  onChooseAgain?: () => void;
  /** The app's name and version as listed, said while it is read. */
  name?: Record<string, string>;
  version?: string;
  onInstalled: (installed: InstalledPlugin) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const [review, setReview] = useState<AppPackageReview | null>(null);
  const [tenancies, setTenancies] = useState<AppTenancy[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [settingUp, setSettingUp] = useState<(InstalledPlugin & { installId: string }) | null>(null);
  // An app in the trash is restored, not installed again: its review says so, as Server › Apps' does.
  const [inTrash, setInTrash] = useState(false);
  // The review's window says it reads the app from the press on, and why it
  // couldn't, with another try.
  const packages = useAppPackageRead(setReview);

  useEffect(() => {
    const what = file ? { source: "file" as const, name: file.name, detail: formatFileSize(file.size) }
      : github ? { source: "github" as const, name: github }
      : { source: "catalog" as const, name: name ? appText(name, i18n.language) : undefined, detail: version ? t("apps.version", { version }) : undefined };
    const reading = (signal: AbortSignal) => (file ? uploadAppPackage(session, file, signal) : github ? fetchGitHubApp(session, github, signal)
      : fetchCatalogApp(session, catalogId, appId, signal));
    packages.read(what, (signal) => Promise.all([reading(signal).catch((failure: unknown) => {
      // A release holding an app on the app platform is the platform's to read.
      if (github && onOtherKind && failure instanceof LeafenApiError && failure.code === appPlatformErrorCodes.githubOtherKind) onOtherKind();
      throw failure;
    }), listInstalledApps(session, signal)]).then(([package_, listed]) => {
      setTenancies(listed.tenancies ?? []);
      setInTrash(listed.installs.some((install) => install.appId === package_.appId && Boolean(install.removedAt)));
      onRead?.();
      return package_;
    }), (failure) => file ? appPackageRefusal(failure, t, t("apps.uploadFailed"), "file")
      : appPackageRefusal(failure, t, t(github ? "apps.market.github.readFailed" : "apps.browse.fetchFailed")));
    // One flow reads its app once.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function install(acceptDataRemovals: boolean, personCredentials?: boolean) {
    if (!review) return;
    setBusy(true);
    try {
      // A new install opens to every organization's members, the review said so; each organization turns it off in its settings.
      const installed = await installAppPackage(session, review, acceptDataRemovals, personCredentials);
      const done: InstalledPlugin = { name: appText(installed.name, i18n.language), version: installed.version, slug: installed.slug,
        change: review.installed ? review.installed.change || "update" : undefined };
      if (installed.permissions.some((permission: AppPermission) => SETUP_KINDS.includes(permission.kind))) {
        setSettingUp({ ...done, installId: installed.installId });
      } else {
        onInstalled(done);
      }
    } catch (failure) {
      setError(appPackageRefusal(failure, t, t("apps.changeFailed", { context: "plugin" })));
    } finally {
      setBusy(false);
    }
  }

  if (settingUp) {
    return (
      <AppSecretsDialog session={session} installId={settingUp.installId} name={settingUp.name} tenancies={tenancies}
        onClose={() => onInstalled(settingUp)} />
    );
  }
  return review || packages.reading ? (
    <AppPackageReviewDialog review={review} reading={packages.reading} onReadAgain={file && onChooseAgain ? onChooseAgain : packages.again}
      busy={busy} inTrash={inTrash} error={error}
      onInstall={(acceptDataRemovals, personCredentials) => void install(acceptDataRemovals, personCredentials)} onClose={onClose} />
  ) : null;
}
