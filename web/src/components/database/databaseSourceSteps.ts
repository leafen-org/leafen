import { useTranslation } from "react-i18next";
import { newId } from "@/lib/ids";
import { useOptionalProductToast } from "@/lib/productToast";
import { startNativeEditorCommand } from "../editor/nativeEditorUndoOwner";
import { stepBackNativeEditorCommand } from "../editor/nativeEditorUndoScopes";
import type { DatabaseDataSourcesSurface } from "./databaseDataSourcesContext";

/**
 * A source's move or its going to the trash as a step of the page's ⌘Z from the press on: a ⌘Z pressed while the
 * server is at it waits for it and takes it back, not what was done before it. Not done, it leaves the history.
 * Where the page keeps none, the notice takes it back itself (stepBackNativeEditorCommand's `own`).
 */
export function startSourceStep(surface: DatabaseDataSourcesSurface, kind: "move" | "trash", dataSourceId: string) {
  const user = surface.session?.user.id, key = `data-source-${kind}:${dataSourceId}:${newId()}`;
  const started = user ? startNativeEditorCommand(`${surface.workspaceId}/${surface.pageId}/${user}`, key) : null;
  return { key, land: (step: (forward: boolean) => Promise<boolean>) => started?.land(step), fail: () => started?.fail(),
    /** Asked to go back already, it is said by nothing. */
    get asked() { return started?.asked ?? false; } };
}

/**
 * Sends a source, named `title`, to the trash with its views, once the person has said so in "데이터 소스 관리" or
 * deleting its last view, and says it went.
 *
 * It is a step of the page's ⌘Z, which brings it back and ⌘⇧Z sends again; the notice's "실행 취소" is the page's
 * ⌘Z: it takes back the page's latest step, the trash or what was done after it (a title typed meanwhile goes, the
 * source staying in the trash). Where the page keeps no history, the notice brings the source back itself. Brought
 * back, its notice goes.
 */
export function useDataSourceTrash(surface: DatabaseDataSourcesSurface | null) {
  const { t } = useTranslation("databaseView");
  const toast = useOptionalProductToast();
  return async (dataSourceId: string, title: string): Promise<boolean> => {
    if (!surface) return false;
    const command = startSourceStep(surface, "trash", dataSourceId);
    if (!await surface.trash(dataSourceId)) {
      command.fail();
      return false;
    }
    const message = t("databaseView:dataSourceTrashed", { title });
    if (!command.asked) toast?.notify(message, "default",
      { label: t("databaseView:undo"), onClick: () => stepBackNativeEditorCommand(command.key, () => { void surface.restore(dataSourceId); }) });
    command.land(async (forward) => {
      const done = forward ? await surface.trash(dataSourceId) : await surface.restore(dataSourceId);
      if (done && !forward) toast?.dismissMessage(message);
      return done;
    });
    return true;
  };
}
