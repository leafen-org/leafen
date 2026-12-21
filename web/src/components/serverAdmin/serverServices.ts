import type { TFunction } from "i18next";
import { administratorServiceIds, administratorServiceStates, type AdministratorService } from "@/administratorWire.generated";
import { openOutsidePage } from "@/lib/outsidePage";
import { isPackagedClient } from "@/lib/packagedOrigins";
import { PAGES_PATH, pushRoute } from "@/lib/router";
import { serverPath } from "@/lib/serverOrigin";
import { serviceIconUrl, type LeafenService } from "../../../../shared-web/src/serviceIcons";

/** The service's own icon, at twice the size its line in "앱 관리" draws it (ManageApps.module.css .icon). */
const markOf = (id: string) => serviceIconUrl(id as LeafenService, 88);

/** A service of the server as its line in the server management page shows it. */
export type ServerServiceLine = {
  /** Its name. */
  name: string;
  /** Its mark's picture, an address of the server's; "" when it gives none. */
  icon: string;
  /** Goes to the service, as its card in the service chooser does. */
  open: () => void;
};

/**
 * The screens' words for the services Leafen makes: the service chooser's,
 * and the server management page's own where the chooser has none yet.
 */
const SERVICE_NAMES: Readonly<Record<string, "desktopLanding:pages" | "desktopLanding:messenger" | "serviceData.names.drive" | "desktopLanding:office">> = {
  pages: "desktopLanding:pages",
  messenger: "desktopLanding:messenger",
  drive: "serviceData.names.drive",
  office: "desktopLanding:office",
};

/**
 * What a service the server answers is called, how it is marked and where
 * "열기" goes — the one place its line takes the three from. The pages are
 * this web app itself, so the screens know all three. Any other service —
 * the messenger, the drive, the office, an app the platform has installed — is a web app
 * of its own and gives its own mark and address. It is called by the
 * screens' word for it where they have one (the server gives its names in
 * Korean and English alone), else by the name it gives. Undefined for a
 * service that gives no name or no address of this server's.
 */
export function serverServiceLine(service: AdministratorService, t: TFunction<["serverConsole", "desktopLanding"]>): ServerServiceLine | undefined {
  const { id, name: given = "", path = "", icon = "" } = service;
  const name = Object.hasOwn(SERVICE_NAMES, id) ? t(SERVICE_NAMES[id]) : given;
  if (id === administratorServiceIds.pages) return { name, icon: markOf(id), open: () => pushRoute(PAGES_PATH) };
  // One turned off gives no mark or address of its own: it is drawn with the screens' own icon, and opens nowhere.
  if (service.state === administratorServiceStates.off && name) {
    return { name, icon: Object.hasOwn(SERVICE_NAMES, id) ? markOf(id) : "", open: () => undefined };
  }
  if (!name || !/^\/(?!\/)/u.test(path)) return undefined;
  return { name, icon: Object.hasOwn(SERVICE_NAMES, id) ? markOf(id) : icon, open: () => openServiceAddress(path) };
}

/**
 * Opens a service that is a web app of its own: in place in a browser; from
 * the phone app, whose window holds the pages alone, in the phone's browser.
 */
export function openServiceAddress(path: string) {
  if (isPackagedClient()) void openOutsidePage(serverPath(path));
  else window.location.assign(path);
}
