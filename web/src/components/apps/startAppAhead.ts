import { routeInfoFromPath } from "@/lib/router";
import { keptRuntimeConfig } from "@/lib/runtimeConfigService";
import type { Session } from "@/types";
import { AppHostScreen } from "./appHostScreen";
import { startOpening } from "./appOpening";

/**
 * An app's address opened by someone signed in: its screen's code, the apps
 * they may use and a session of this one are asked for as the page starts,
 * beside the product's code and the account's first reads, not once those
 * have come. Only where the server had the app platform when it last said so
 * here; the screen asks for itself otherwise (AppHost). Asked again for the
 * same sign-in, as the disk's copies of it were read, it does nothing.
 */
export function startAppAhead(session: Session | null) {
  const route = routeInfoFromPath(window.location.pathname);
  if (!session || route.kind !== "app" || !keptRuntimeConfig()?.appPlatform) return;
  startOpening(session, route.slug);
  void AppHostScreen.preload().catch(() => undefined);
}
