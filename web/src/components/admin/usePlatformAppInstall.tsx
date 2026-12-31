import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { formatFileSize } from "@/components/database/files";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { serviceStaysOffText } from "@/lib/serviceTurnOnRefusal";
import type { Session } from "@/types";
import { appText } from "./administratorAppsApi";
import type { AppChange } from "./appInstallWords";
import { PlatformAppReviewDialog, type PlatformReview, type PlatformReviewed } from "./PlatformAppReviewDialog";
import { changePlatformApp, setPlatformGuests, type PlatformPackageAbout } from "./platformAppsApi";
import {
  checkPlatformBrought, checkPlatformFromCatalog, checkPlatformPackage, installPlatformBrought, installPlatformFromCatalog, installPlatformGitHub, installPlatformPackage, readPlatformGitHub,
  type PlatformBrought, type PlatformGitHubRelease, type PlatformInstallAnswers,
} from "./platformAppsInstall";
import type { PlatformInstalled } from "./platformAskedApi";
import { PlatformRefused } from "./platformAnswered";
import { asksBefore } from "./platformAsksBefore";
import { platformRefusalText } from "./platformRefusals";
import { useAppPackageRead } from "./useAppPackageRead";

// An app read for its review, and how it installs once the administrator says yes.
type Reviewed = { facts: PlatformReview; slug: string; install: (answers: PlatformInstallAnswers) => Promise<PlatformInstalled> };

/** A catalog's app as its install reads it. */
type CatalogApp = Pick<AppCatalogEntry, "catalogId" | "id" | "name" | "version" | "iconUrl">;

// What a read comes to: the app's review, or what is done in its place.
type Read = { review: Reviewed } | { instead: () => void };

// A package's review as the platform read it: from its file or a GitHub release, each service's reason in the reader's words.
function aboutFacts(about: PlatformPackageAbout, outside: PlatformReview["outside"]): PlatformReview {
  return {
    id: about.id, name: about.name, version: about.version, developer: about.developer, signedBy: about.signedBy, license: about.license,
    asks: about.asks ?? asksBefore(about), olderServer: !about.asks, uses: about.uses, links: about.links, guestLinks: about.guestLinks, peopleGive: about.peopleGive,
    reviewed: about.reviewed, reads: about.reads, boxes: about.boxes, unready: about.unready, toGive: about.toGive, asksAgain: about.asksAgain,
    drive: about.drive, description: about.description, changes: about.changes, who: about.who, source: about.source,
    nameClaimed: about.nameClaimed, developerClaimed: about.developerClaimed,
    installedVersion: about.installed?.version, change: about.installed && (about.installed.change || "update"), revoked: about.revoked, newer: about.newer, outside,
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
 * once it has, and what that did to the version there; one whose drive
 * didn't come on with it says so in the review's place. The newest release of an app installed from GitHub, asked for
 * by its slug, is reviewed against the version installed, or said to be it —
 * such an app is never updated by itself.
 */
export function usePlatformAppInstall(session: Session, { installed }: {
  installed: (slug: string, name: string, version: string, change?: AppChange) => void;
}): {
  fromCatalog: (app: CatalogApp) => void;
  /** chooseAgain: another file chosen, for one that couldn't be read. */
  fromFile: (file: File, chooseAgain?: () => void) => void;
  fromGitHub: (release: PlatformGitHubRelease, read: GitHubRead) => void;
  /** One a link brought, which waits for the administrator (internal/platform/share_install.go). */
  fromLink: (brought: PlatformBrought) => void;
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
  function fromCatalog(app: CatalogApp) {
    begin();
    packages.read({ source: "catalog", name: appText(app.name, i18n.language), detail: app.version }, async (signal) => {
      const about = await checkPlatformFromCatalog(session, app, signal);
      return { review: { slug: about.slug, facts: { ...aboutFacts(about, undefined), iconUrl: app.iconUrl },
        install: (answers) => installPlatformFromCatalog(session, app, about.digest, answers) } };
    }, (failure) => platformRefusalText(failure, t, t("apps.reading.catalogFailed")));
  }

  function fromFile(file: File, again?: () => void) {
    begin(again);
    packages.read({ source: "file", name: file.name, detail: formatFileSize(file.size) }, async (signal) => {
      const about = await checkPlatformPackage(session, file, signal);
      return { review: { slug: about.slug, facts: aboutFacts(about, "file"), install: (answers) => installPlatformPackage(session, file, answers) } };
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
        return { review: { slug: about.slug, facts: aboutFacts(about, "github"), install: (answers) => installPlatformGitHub(session, release, about.sha256, answers) } };
      } catch (failure) {
        if (otherKind && failure instanceof PlatformRefused && failure.code === "page_plugin_release") return { instead: otherKind };
        throw failure;
      }
    }, (failure) => platformRefusalText(failure, t, t("apps.market.github.readFailed")));
  }

  // What a link brought, read like any package: Leafen's own list answers for one it has, and says so.
  function fromLink(brought: PlatformBrought) {
    begin();
    packages.read({ source: "link", name: brought.name, detail: "" }, async (signal) => {
      const about = await checkPlatformBrought(session, brought, signal);
      return { review: { slug: about.slug, facts: aboutFacts(about, about.reviewed ? undefined : "file"), install: (answers) => installPlatformBrought(session, brought, about.digest, answers) } };
    }, (failure) => platformRefusalText(failure, t, t("apps.reading.linkFailed")));
  }

  async function install({ chosen, ...answers }: PlatformReviewed) {
    if (!review) return;
    setBusy(true);
    setError("");
    try {
      // The version the platform says it installed is the one told, whatever the review read.
      const done = await review.install(answers);
      // Kept to the administrator by the install itself, it opens to those chosen once it is in: never to more on the way.
      if (chosen) {
        try {
          await changePlatformApp(session, "audience", { app: `app:${done.slug || review.slug}`, ...chosen });
          // Its address was opened for the app as it was given then: said again for those it is given to now.
          if (answers.guests === "address") await setPlatformGuests(session, `app:${done.slug || review.slug}`, "address");
        } catch (failure) {
          announceAppsChanged();
          setReview((now) => now && { ...now, facts: { ...now.facts, change: "unchanged", installedVersion: done.version || now.facts.version } });
          setError(platformRefusalText(failure, t, t("apps.platform.whoUnsaved")));
          return;
        }
      }
      announceAppsChanged();
      // Installed all the same, the app is without the drive its review said would come on.
      if (done.drive === "off") {
        setReview((now) => now && { ...now, facts: { ...now.facts, change: "unchanged", installedVersion: done.version || now.facts.version } });
        setError([t("apps.platform.driveNotOn"), serviceStaysOffText(done.driveCause ?? "")].join(" "));
        return;
      }
      setReview(null);
      installed(done.slug || review.slug, review.facts.name, done.version || review.facts.version, review.facts.change);
    } catch (failure) {
      setError(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setBusy(false);
    }
  }

  const { reading } = packages;
  const again = reading?.source === "file" ? chooseAgain && (() => { packages.stop(); chooseAgain(); }) : packages.again;
  const dialog = review || reading ? (
    <PlatformAppReviewDialog session={session} review={review?.facts ?? null} reading={reading} onReadAgain={again} busy={busy} error={error}
      onInstall={(answers) => void install(answers)} onClose={() => { packages.stop(); setReview(null); }} />
  ) : null;
  return { fromCatalog, fromFile, fromGitHub, fromLink, dialog };
}
