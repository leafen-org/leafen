import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import { administratorServiceIds, administratorServiceStates } from "@/administratorWire.generated";
import type { AppCatalogEntry, AppCatalogNewer } from "@/appPlatformWire.generated";
import { versionTooNew } from "@/components/admin/selfUpdateWords";
import type { PlatformApp, PlatformOverview } from "@/components/admin/platformAppsApi";
import type { PlatformRemoved, PlatformTaken } from "@/components/admin/platformExportApi";
import type { PlatformLeftManaged } from "@/components/admin/platformManagersApi";

// What "앱 관리" lists, one line an app: the services Leafen makes and the
// apps installed on the app platform, read from the two that know them — the
// server's services (GET /admin/services) and the platform's administration
// — and the trusted catalogs' list, which knows a newer version.

/** An app with a newer version a trusted catalog lists. */
export type AppUpdate = { app: PlatformApp; entry: AppCatalogEntry };

export type ManagedApps = {
  /** The newest version this server can run of each installed app that has one. */
  updates: AppUpdate[];
  /** The newest version of each app that needs a newer Leafen than this server runs for it: the app's line says so. */
  tooNew: { app: PlatformApp; newer: AppCatalogNewer }[];
  /** The services on, the pages first; then the apps installed with no newer version. */
  services: AdministratorService[];
  apps: PlatformApp[];
  /** The services turned off, by an administrator or by the server's settings. */
  off: AdministratorService[];
  /** The apps removed whose data is kept. */
  removed: PlatformRemoved[];
  /** Those whose data was deleted, and that the reader exported before. */
  taken: PlatformTaken[];
  /** Those of nothing but files a rule keeps, which someone else managed. */
  left: PlatformLeftManaged[];
};

/** What a service runs as once a change that waits for the server's start applies. */
export const serviceOn = (service: AdministratorService) => (service.next ?? service.state) !== administratorServiceStates.off;

/** What the trusted catalogs list of an installed app at the version installed, but for a version revoked since. */
const listedOf = (app: PlatformApp, catalog: readonly AppCatalogEntry[]) => catalog.filter((entry) => entry.kind === "service-app"
  && entry.slug === app.slug && entry.installedVersion === app.version && !entry.revoked);

/** The version a trusted catalog has to update an installed app to: later than the one installed, and one this server can run. */
export const newerVersionOf = (app: PlatformApp, catalog: readonly AppCatalogEntry[]): AppCatalogEntry | undefined =>
  listedOf(app, catalog).find((entry) => entry.installedChange === "update" && entry.fits);

/** Its newest version, where that needs a newer Leafen than this server runs. */
export function tooNewVersionOf(app: PlatformApp, catalog: readonly AppCatalogEntry[]): AppCatalogNewer | undefined {
  for (const entry of listedOf(app, catalog)) {
    const newer = versionTooNew(entry);
    if (newer) return newer;
  }
  return undefined;
}

/** The services Leafen makes among the server's lines; an installed app has a line there too, which the platform says more of. */
const isService = (service: AdministratorService) => !service.id.startsWith("app:");

export function managedApps(list: AdministratorServiceList | null, platform: PlatformOverview | null, catalog: readonly AppCatalogEntry[]): ManagedApps {
  const services = (list?.items ?? []).filter(isService);
  const apps = platform?.apps ?? [];
  const updates = apps.flatMap((app) => {
    const entry = newerVersionOf(app, catalog);
    return entry ? [{ app, entry }] : [];
  });
  return {
    updates,
    tooNew: apps.flatMap((app) => {
      const newer = tooNewVersionOf(app, catalog);
      return newer ? [{ app, newer }] : [];
    }),
    services: services.filter(serviceOn),
    apps: apps.filter((app) => !updates.some((update) => update.app.id === app.id)),
    off: services.filter((service) => !serviceOn(service)),
    removed: platform?.removed ?? [],
    taken: platform?.taken ?? [],
    left: platform?.leftManaged ?? [],
  };
}

/** Whether the office goes with the drive turned off: it runs on the drive, and is on now. */
export const officeGoesWith = (service: AdministratorService, services: readonly AdministratorService[]) =>
  services.some((each) => each.needs === service.id && serviceOn(each));

/** A service off only while the one it needs is: turned on with it, not by itself. */
export const waitsForNeeded = (service: AdministratorService, services: readonly AdministratorService[]) =>
  Boolean(service.needs) && services.some((each) => each.id === service.needs && !serviceOn(each));

export const isPagesService = (service: AdministratorService) => service.id === administratorServiceIds.pages;
