import { useEffect } from "react";
import { useProductPages } from "@/components/product/productPagesContext";
import type { Session } from "@/types";
import { letGoOfAppData } from "../../../../shared-web/src/appDataKept";
import type { PagesApps } from "./platformPageApps";

// What was looked at last: the blocks of one page look once, not each.
let looked = "";

/**
 * Lets go of what the platform's apps left in this browser for the person
 * (shared-web appDataKept.ts) in a workspace whose organization turned the
 * app off in its pages, and in those the person is no longer in: no page
 * there draws the app for them again, and nothing else reads it. Looked at
 * where an app stands in a page of `workspaceId`, once the server said which
 * are off there.
 */
export function useAppDataOfWorkspaces(session: Session | null | undefined, { off, offUnread, loaded }: PagesApps, workspaceId: string | undefined): void {
  const workspaces = useProductPages()?.workspaces;
  const userId = session?.user.id;
  const turnedOff = loaded && !offUnread ? off.map(({ slug }) => slug).sort().join(" ") : "";
  // Which workspaces are the person's is known once there is one.
  const theirs = workspaces?.length ? workspaces.map(({ id }) => id).sort().join(" ") : null;
  useEffect(() => {
    const now = JSON.stringify([userId, workspaceId, turnedOff, theirs]);
    if (!userId || !loaded || !workspaceId || looked === now) return;
    looked = now;
    const slugs = turnedOff.split(" "), kept = theirs?.split(" ");
    void letGoOfAppData((place) => place.user === userId && place.workspace !== ""
      && (place.workspace === workspaceId ? slugs.includes(place.slug) : kept !== undefined && !kept.includes(place.workspace)));
  }, [loaded, theirs, turnedOff, userId, workspaceId]);
}
