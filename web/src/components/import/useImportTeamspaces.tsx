import { Suspense, useState, type ReactNode } from "react";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { lazyScreen } from "@/lib/lazyScreen";
import { canCreateNativeTeamspace } from "@/lib/nativeWorkspaceRolePolicy";
import { takesPrivatePages } from "@/lib/privatePlaces";
import type { Session } from "@/types";
import { useProductPages } from "../product/productPagesContext";
import { useTeamspacePlaces } from "../useMovePlaces";
import type { CsvImportPlace, CsvImportTeamspace } from "./CsvImportPlacePicker";

const TeamspaceDialog = lazyScreen(() =>
  import("@/components/TeamspaceDialog").then(({ TeamspaceDialog }) => ({ default: TeamspaceDialog })),
);

/**
 * The teamspaces an import window's "위치 가져오기" lists, and its "+ 새
 * 팀스페이스" for a reader who may make one there: the row opens the window
 * that makes a teamspace over the import window, and the teamspace made
 * there becomes the import's place, listed with the others; closed without
 * making one, the place stays. One who may put nothing into private pages
 * there (privatePlaces) is offered none, as the server refuses it: the first
 * teamspace they may add to stands for them.
 */
export function useImportTeamspaces(session: Session, workspaceId: string, onMade: (place: CsvImportPlace) => void): {
  teamspaces: CsvImportTeamspace[];
  /** Opens the window that makes one; none for a reader who may not. */
  onNewTeamspace?: () => void;
  /** Whether the import may go to the reader's private pages. */
  privatePlace: boolean;
  /** The place an import goes for the one chosen. */
  placed(chosen: CsvImportPlace): CsvImportPlace;
  /** Whether a place still has to be chosen: private pages it may not go to, with no teamspace to stand for them. */
  needsPlace(place: CsvImportPlace): boolean;
  /** That window, while it is open. */
  window: ReactNode;
} {
  const workspace = useProductPages()?.workspaces?.find(({ id }) => id === workspaceId);
  const { places, ownersOnlyCreate, readAgain } = useTeamspacePlaces(session, workspaceId);
  const [making, setMaking] = useState(false);
  const mayMake = Boolean(workspace && !workspace.guest && ownersOnlyCreate !== null
    && canCreateNativeTeamspace(workspace, ownersOnlyCreate));
  const teamspaces = places.filter(({ teamspaceId }) => teamspaceId);
  const privatePlace = takesPrivatePages(workspace);
  return {
    teamspaces,
    privatePlace,
    placed: (chosen) => (chosen.kind !== "private" || privatePlace || !teamspaces[0] ? chosen
      : { kind: "teamspace", teamspaceId: teamspaces[0].teamspaceId, label: teamspaces[0].label, icon: teamspaces[0].icon }),
    needsPlace: (place) => place.kind === "private" && !privatePlace,
    onNewTeamspace: mayMake ? () => setMaking(true) : undefined,
    window: making && workspace ? (
      <Suspense fallback={null}>
        <ErrorBoundary scope="import-teamspace-dialog">
          <TeamspaceDialog session={session} workspace={workspace} initialView="create"
            onCreated={(made) => {
              onMade({ kind: "teamspace", teamspaceId: made.id, label: made.name, icon: made.icon });
              readAgain();
            }}
            onClose={() => setMaking(false)} />
        </ErrorBoundary>
      </Suspense>
    ) : null,
  };
}
