import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import { administratorServiceIds, administratorServiceStates } from "@/administratorWire.generated";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import type { PlatformApp, PlatformOverview, PlatformRemoved } from "@/components/admin/platformAppsApi";

// What "앱 관리" lists, one line an app: the services Leafen makes and the
// apps installed on the app platform, read from the two that know them — the
// server's services (GET /admin/services) and the platform's administration
// — and the trusted catalogs' list, which knows a newer version.

/** An app with a newer version a trusted catalog lists. */
export type AppUpdate = { app: PlatformApp; entry: AppCatalogEntry };

export type ManagedApps = {
  /** The newest version of each installed app that has one. */
  updates: AppUpdate[];
  /** The services on, the pages first; then the apps installed with no newer version. */
  services: AdministratorService[];
  apps: PlatformApp[];
  /** The services turned off, by an administrator or by the server's settings. */
  off: AdministratorService[];
  /** The apps removed whose data is kept. */
  removed: PlatformRemoved[];
};

/** What a service runs as once a change that waits for the server's start applies. */
export const serviceOn = (service: AdministratorService) => (service.next ?? service.state) !== administratorServiceStates.off;

/** A newer version of an installed app, as a trusted catalog lists it: later than the one installed, and not revoked since. */
export function updateOf(app: PlatformApp, catalog: readonly AppCatalogEntry[]): AppCatalogEntry | undefined {
  return catalog.find((entry) => entry.kind === "service-app" && entry.slug === app.slug && entry.installedVersion === app.version
    && entry.installedChange === "update" && !entry.revoked);
}

/** The services Leafen makes among the server's lines; an installed app has a line there too, which the platform says more of. */
const isService = (service: AdministratorService) => !service.id.startsWith("app:");

export function managedApps(list: AdministratorServiceList | null, platform: PlatformOverview | null, catalog: readonly AppCatalogEntry[]): ManagedApps {
  const services = (list?.items ?? []).filter(isService);
  const apps = platform?.apps ?? [];
  const updates = apps.flatMap((app) => {
    const entry = updateOf(app, catalog);
    return entry ? [{ app, entry }] : [];
  });
  return {
    updates,
    services: services.filter(serviceOn),
    apps: apps.filter((app) => !updates.some((update) => update.app.id === app.id)),
    off: services.filter((service) => !serviceOn(service)),
    removed: platform?.removed ?? [],
  };
}

/** Whether the office goes with the drive turned off: it runs on the drive, and is on now. */
export const officeGoesWith = (service: AdministratorService, services: readonly AdministratorService[]) =>
  services.some((each) => each.needs === service.id && serviceOn(each));

/** A service off only while the one it needs is: turned on with it, not by itself. */
export const waitsForNeeded = (service: AdministratorService, services: readonly AdministratorService[]) =>
  Boolean(service.needs) && services.some((each) => each.id === service.needs && !serviceOn(each));

export const isPagesService = (service: AdministratorService) => service.id === administratorServiceIds.pages;
