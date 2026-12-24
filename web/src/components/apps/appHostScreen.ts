import { lazyScreen } from "@/lib/lazyScreen";

/**
 * An installed app's own page. The boot holds it, as an app's address opens
 * at it (startAppAhead.ts); a signed-in page fetches its code ahead for the
 * press that opens an app (AuthenticatedProductRoute.tsx), and no other page does.
 */
export const AppHostScreen = lazyScreen(() => import("./AppHost"), { entry: true });
