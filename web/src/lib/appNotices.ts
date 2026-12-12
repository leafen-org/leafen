import type { Session } from "@/types";
import { useDesktopNotices } from "./desktopNotices";
import { useAppComputerMarkOnPush } from "./desktopPush";

/**
 * The person's notices beside the product: the packaged app's own
 * (desktopNotices.ts), and a browser's push subscription kept with the mark
 * of the desktop app on its computer (appComputerMark.ts).
 */
export function usePersonNotices(session: Session, workspaceIds: readonly string[]) {
  useDesktopNotices(session, workspaceIds);
  useAppComputerMarkOnPush(session);
}
