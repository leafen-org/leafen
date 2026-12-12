import type { ComponentType } from "react";
import type { AdministratorService } from "@/administratorWire.generated";
import { PagesStackIcon } from "@/icons/leafen";
import { PAGES_PATH } from "@/lib/router";

/**
 * A service of the server as its line in the server management page's
 * services names it: its name, the service chooser's for it, its mark, and
 * where "열기" goes — the service itself, as the chooser's card does. Each
 * service the server answers gets one entry here, its line drawn the same
 * way as the others (ServiceRow).
 */
export type ServerServiceKind = {
  /** The service's name, a key of the chooser's words (desktopLanding). */
  nameKey: string;
  Icon: ComponentType<{ size?: "small" | "regular"; "aria-hidden"?: boolean }>;
  /** The service's own start. */
  path: string;
};

const SERVICE_KINDS: Record<AdministratorService["id"], ServerServiceKind> = {
  pages: { nameKey: "pages", Icon: PagesStackIcon, path: PAGES_PATH },
};

/** The service's name, mark and start, or undefined for one this build doesn't know. */
export function serverServiceKind(id: string): ServerServiceKind | undefined {
  return Object.hasOwn(SERVICE_KINDS, id) ? SERVICE_KINDS[id as AdministratorService["id"]] : undefined;
}
