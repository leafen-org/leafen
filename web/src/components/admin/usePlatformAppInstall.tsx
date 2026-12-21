import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { formatFileSize } from "@/components/database/files";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import { appText } from "./administratorAppsApi";
import type { AppChange } from "./appInstallWords";
import { PlatformAppReviewDialog, type PlatformReview } from "./PlatformAppReviewDialog";
import {
  checkPlatformFromCatalog, checkPlatformPackage, installPlatformFromCatalog, installPlatformGitHub, installPlatformPackage, PlatformRefused, readPlatformGitHub,
  type PlatformGitHubRelease, type PlatformInstalled, type PlatformPackageAbout,
} from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import { useAppPackageRead } from "./useAppPackageRead";

/**
 * What opens an app once it is installed: asked at the press that installs it, so a tab it opens is the press's own
 * (shared-web ownPlaces.ts openOwnPlaceLater), and told the app's slug once it is in, or that it isn't.
 */
export type OpensInstalled = () => { to: (slug: string) => void; no: () => void };

// An app read for its review, how it installs once the administrator says yes, and what opens it then.
type Reviewed = { facts: PlatformReview; slug: string; install: (trust: boolean) => Promise<PlatformInstalled>; opens?: OpensInstalled };

/** A catalog's app as its install reads it. */
type CatalogApp = Pick<AppCatalogEntry, "catalogId" | "id" | "name" | "version" | "iconUrl">;

// What a read comes to: the app's review, or what is done in its place.
type Read = { review: Reviewed } | { instead: () => void };

// A package's review as the platform read it: from its file or a GitHub release, each service's reason in the reader's words.
function aboutFacts(about: PlatformPackageAbout, outside: PlatformReview["outside"]): PlatformReview {
  return {
    name: about.name, version: about.version, developer: about.developer, signedBy: about.signedBy, license: about.license,
    uses: about.uses.map((use) => ({ ...use, says: use.says ?? use.why })), agent: about.agent, notices: about.notices, schedules: about.schedules,
    installedVersion: about.installed?.version, change: about.installed && (about.installed.change || "update"), installedUses: about.installed?.uses, revoked: about.revoked, outside,
    network: about.network, installedNetwork: about.installed ? about.installed.network ?? [] : undefined, sockets: about.sockets,
    credentials: about.credentials, logins: about.logins, direct: about.direct, webhooks: about.webhooks, endpoints: about.endpoints,
    publicEndpoints: about.publicEndpoints, tables: about.tables, events: about.events, device: about.device, webrtc: about.webrtc,
    guests: about.guests,
  };
}

/** A GitHub release to read: what its window calls it, and what else it may come to. */
export type GitHubRead = {
  /** The address as given, or the installed app's name with its repository beside it. */
  name: string;
  detail?: string;
  /** Its review came, in place of where its address was asked. */
  read?: () => void;
  /** The release holds a page plugin instead. */
  otherKind?: () => void;
  /** The release is the version installed. */
  upToDate?: (version: string) => void;
};

/**
 * Installing an app on the app platform: one a catalog lists, read from its
 * entry; a package's file, or a GitHub release's package, read by the
 * platform first — apps from outside the lists, which their review says. A
 * package is read in the review's own window, one at a time, as a page
 * plugin's is (useAppPackageRead): it says what it reads from the press on,
 * why it couldn't, and stops when it is closed. Each is reviewed
 * (PlatformAppReviewDialog) before it installs; `installed` names its slug
 * once it has, and what that did to the version there. A catalog's app may
 * open as soon as it is in (`opens`). The newest release of an app installed from GitHub, asked for
 * by its slug, is reviewed against the version installed, or said to be it —
 * such an app is never updated by itself.
 */
export function usePlatformAppInstall(session: Session, { installed }: {
  installed: (slug: string, name: string, version: string, change?: AppChange) => void;
}): {
  fromCatalog: (app: CatalogApp, opens?: OpensInstalled) => void;
  /** chooseAgain: another file chosen, for one that couldn't be read. */
  fromFile: (file: File, chooseAgain?: () => void) => void;
  fromGitHub: (release: PlatformGitHubRelease, read: GitHubRead) => void;
  dialog: ReactNode;
} {
  const { t, i18n } = useTranslation("serverConsole");
  const [review, setReview] = useState<Reviewed | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [chooseAgain, setChooseAgain] = useState<(() => void) | undefined>();
  const packages = useAppPackageRead<Read>((read) => "review" in read ? setReview(read.review) : read.instead());

  function begin(again?: () => void) {
    setError("");
    setReview(null);
    setChooseAgain(() => again);
  }

  // A catalog's app read for its review from its package itself, as a file's, never by the entry's word for what it
  // uses and reaches: installing it names the digest the review read, and a package changed since is refused.
  function fromCatalog(app: CatalogApp, opens?: OpensInstalled) {
    begin();
    packages.read({ source: "catalog", name: appText(app.name, i18n.language), detail: app.version }, async (signal) => {
      const about = await checkPlatformFromCatalog(session, app, signal);
      return { review: { slug: about.slug, facts: { ...aboutFacts(about, undefined), iconUrl: app.iconUrl },
        install: (trust) => installPlatformFromCatalog(session, app, about.digest, trust), opens } };
    }, (failure) => platformRefusalText(failure, t, t("apps.reading.catalogFailed")));
  }

  function fromFile(file: File, again?: () => void) {
    begin(again);
    packages.read({ source: "file", name: file.name, detail: formatFileSize(file.size) }, async (signal) => {
      const about = await checkPlatformPackage(session, file, signal);
      return { review: { slug: about.slug, facts: aboutFacts(about, "file"), install: (trust) => installPlatformPackage(session, file, trust) } };
    }, (failure) => platformRefusalText(failure, t, t("apps.uploadFailed")));
  }

  // A GitHub release read for its review: installing it names the package's checksum the review read.
  function fromGitHub(release: PlatformGitHubRelease, { name, detail, read, otherKind, upToDate }: GitHubRead) {
    begin();
    packages.read({ source: "github", name, detail }, async (signal) => {
      try {
        const about = await readPlatformGitHub(session, release, signal);
        if (upToDate && about.installed?.version === about.version) return { instead: () => upToDate(about.version) };
        if (!signal.aborted) read?.();
        return { review: { slug: about.slug, facts: aboutFacts(about, "github"), install: (trust) => installPlatformGitHub(session, release, about.sha256, trust) } };
      } catch (failure) {
        if (otherKind && failure instanceof PlatformRefused && failure.code === "page_plugin_release") return { instead: otherKind };
        throw failure;
      }
    }, (failure) => platformRefusalText(failure, t, t("apps.market.github.readFailed")));
  }

  async function install(trust: boolean) {
    if (!review) return;
    setBusy(true);
    setError("");
    const opening = review.opens?.();
    try {
      // The version the platform says it installed is the one told, whatever the review read.
      const done = await review.install(trust);
      announceAppsChanged();
      setReview(null);
      installed(done.slug || review.slug, review.facts.name, done.version || review.facts.version, review.facts.change);
      opening?.to(done.slug || review.slug);
    } catch (failure) {
      opening?.no();
      setError(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setBusy(false);
    }
  }

  const { reading } = packages;
  const again = reading?.source === "file" ? chooseAgain && (() => { packages.stop(); chooseAgain(); }) : packages.again;
  const dialog = review || reading ? (
    <PlatformAppReviewDialog review={review?.facts ?? null} reading={reading} onReadAgain={again} busy={busy} error={error}
      onInstall={(trust) => void install(trust)} onClose={() => { packages.stop(); setReview(null); }} />
  ) : null;
  return { fromCatalog, fromFile, fromGitHub, dialog };
}
