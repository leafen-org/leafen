import { useEffect, useRef, useState, type ReactNode } from "react";
import { usePathname } from "@/lib/router";
import { useStartChoosing } from "@/lib/startChoice";
import type { Workspace } from "@/types";

type OpenStart = (workspace: Workspace, fallback: () => void, asked: () => boolean) => Promise<void>;

/**
 * What Home's addresses show in `workspace`: Home itself (`home`), or for a
 * guest, who has none — no Home in their sidebar, on a computer or
 * a phone — their start page (GuestHome).
 */
export function homeFor(workspace: Workspace | null, openStart: OpenStart, home: ReactNode): ReactNode {
  return workspace?.guest ? <GuestHome workspace={workspace} openStart={openStart} home={home} /> : home;
}

/**
 * A guest's root and Home's addresses open the shared page they opened last, else the
 * first their sidebar lists (useStartPage), in place of the address, so going
 * back doesn't come here again; the link that brought them in still opens
 * its page. Home shows only when there is no page to open.
 */
function GuestHome({ workspace, openStart, home }: { workspace: Workspace; openStart: OpenStart; home: ReactNode }) {
  const pathname = usePathname();
  // Started at the pages' entrance, the start chooses it (useStartPage).
  const choosing = useStartChoosing();
  const [none, setNone] = useState<string | null>(null);
  const open = useRef(openStart);
  open.current = openStart;
  const workspaceRef = useRef(workspace);
  workspaceRef.current = workspace;
  useEffect(() => {
    if (choosing) return;
    let live = true;
    const asked = workspaceRef.current;
    void open.current(asked, () => setNone(asked.id), () => live);
    return () => { live = false; };
  }, [choosing, pathname, workspace.id]);
  return none === workspace.id ? home : null;
}
