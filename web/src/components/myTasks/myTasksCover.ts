import type { GraphView } from "@/contentGraph";
import type { PagePresentationChange } from "@/components/page/pagePresentation";

/**
 * Writes a change of "내 작업"'s cover where its page keeps its own settings
 * (`save`), the page showing it at once; put back as it was where the server
 * keeps none of it (a file not the workspace's), false then.
 */
export async function changeMyTasksCover(latest: { readonly current: readonly GraphView[] }, save: (config: GraphView["config"]) => Promise<void>,
  change: PagePresentationChange): Promise<boolean> {
  const config = {
    ...(change.cover !== undefined ? { myTasksCover: change.cover || undefined } : {}),
    ...(change.coverPosition !== undefined ? { myTasksCoverPosition: change.coverPosition } : {}),
  };
  try {
    await save(config);
    return true;
  } catch {
    // Waiting for a server out of reach, it stands; refused, it is gone (myTaskViewsKept.ts).
    const kept = latest.current[0]?.config;
    return Object.entries(config).every(([key, value]) => kept?.[key] === value);
  }
}
