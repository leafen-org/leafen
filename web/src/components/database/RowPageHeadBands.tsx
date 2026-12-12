import type { ComponentProps, ReactNode } from "react";
import type { Session } from "@/types";
import { PageGuestBand } from "../page/PageGuestBand";
import { DatabaseRowArchiveBanner } from "./DatabaseRowArchiveBanner";

/**
 * The bands at the top of a database page's scroll, over its cover, as a
 * page's (PageView): a guest's band first (not in a side or center view on a
 * wider screen, whose page under it has one), then its trash band and its
 * archive band.
 */
export function RowPageHeadBands({ session, workspaceId, peek, trashBanner, archive }: {
  session?: Session;
  workspaceId: string;
  peek: boolean;
  trashBanner: ReactNode;
  archive: Omit<ComponentProps<typeof DatabaseRowArchiveBanner>, "workspaceId">;
}) {
  return (
    <>
      {session ? <PageGuestBand session={session} workspaceId={workspaceId} peek={peek} /> : null}
      {trashBanner}
      <DatabaseRowArchiveBanner {...archive} workspaceId={workspaceId} />
    </>
  );
}
