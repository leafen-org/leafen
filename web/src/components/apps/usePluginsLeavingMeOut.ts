import { useEffect, useState } from "react";
import type { UsableApp } from "@/appPlatformWire.generated";
import { listOrganizationApps, type OrganizationApp } from "@/components/settings/organizationAppsApi";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { useOrganizationAppsManaged } from "@/lib/organizationAdministration";
import type { Session } from "@/types";

const NONE: readonly OrganizationApp[] = [];

/**
 * The page plugins on in the person's organization for others than them, for
 * someone who chooses its people: an owner who gave a plugin to one member
 * was left out with the rest, and their own list went on without it, or said
 * that no plugin is offered. Null until known; none for anyone else, who is
 * told of no plugin that isn't theirs, and none where it can't be read.
 */
export function usePluginsLeavingMeOut(session: Session | null | undefined, organizationId: string | null | undefined,
  usable: readonly UsableApp[] | null): readonly OrganizationApp[] | null {
  const manages = useOrganizationAppsManaged(session, organizationId);
  const [read, setRead] = useState<{ organizationId: string; apps: readonly OrganizationApp[] } | null>(null);
  useEffect(() => {
    if (!session || !organizationId || manages !== true) return undefined;
    let latest = 0, live = true;
    const reading = () => {
      const mine = ++latest;
      listOrganizationApps(session, organizationId).then((list) => { if (live && mine === latest) setRead({ organizationId, apps: list.apps }); },
        () => { if (live && mine === latest) setRead((held) => (held?.organizationId === organizationId ? held : { organizationId, apps: NONE })); });
    };
    reading();
    const stop = onAppsChanged(reading);
    return () => { live = false; stop(); };
  }, [manages, organizationId, session]);
  if (!session || !organizationId || (manages !== true && manages !== null)) return NONE;
  if (manages === null || !usable || read?.organizationId !== organizationId) return null;
  return read.apps.filter((app) => app.on && app.status === "active"
    && !usable.some((mine) => mine.installId === app.installId && mine.tenancyKey === `org:${organizationId}`));
}
