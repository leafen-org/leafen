import { type RefObject, useEffect } from "react";
import { LeafenApiError } from "@/apiTransport";
import type { AppGuestSession, AppSession } from "@/appPlatformWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { i18next } from "@/i18n";
import type { Session } from "@/types";
import { asksNoLocation, followAppLocation, locationChanged, type LocationKept, type LocationSaid } from "../../../../shared-web/src/appLocation";
import { followFramePresses, pressedInAt } from "../../../../shared-web/src/framePresses";
import { askAppLocation } from "./AppLocationDialog";
import { readPersonLocation, setPersonLocation } from "./personAppsApi";

export { withoutLocation } from "../../../../shared-web/src/appLocation";

const nameOf = (installId: string) => `plugin:${installId}`;

/** Has the pages open here that read for the plugin look anew at what its person lets it know: they said otherwise. */
export const appLocationSaid = (installId: string) => locationChanged(nameOf(installId));

/**
 * Answers what a page plugin's frame asks of where its person is
 * (shared-web/src/appLocation.ts): asked for it by its name, once, and kept by
 * the server until they change it on their page of the plugins they use
 * (PersonAppLocations). Closed with no answer, it is asked again only once the
 * person pressed in the plugin. One with no one signed in, a guest's, is told
 * that it may not.
 */
export function useAppLocation(session: Session | null | undefined, app: AppSession | AppGuestSession | null, frame: RefObject<HTMLIFrameElement | null>, generation: number) {
  useEffect(() => {
    const own = frame.current;
    if (!app || !own) return undefined;
    if (!session || !("location" in app) || !app.location) return followAppLocation(own, "", asksNoLocation);
    const { installId } = app;
    followFramePresses();
    let closedAt = 0;
    const kept: LocationKept = {
      read: () => readPersonLocation(session, installId).then(({ let: said }) => said, (failure: unknown) => {
        if (failure instanceof LeafenApiError && failure.status < 500) return undefined;
        throw failure;
      }),
      ask: async (): Promise<LocationSaid> => {
        if (closedAt && (pressedInAt(own) ?? 0) < closedAt) return "";
        const said = await askAppLocation(appText(app.name, i18next.language), async (on) => {
          await setPersonLocation(session, installId, on);
          return true;
        });
        closedAt = said ? 0 : performance.now();
        return said;
      },
    };
    return followAppLocation(own, nameOf(installId), kept);
    // The channel is the frame's, which stands as long as its app and its opening.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, generation, session?.user.id]);
}
