import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { errorField } from "@/lib/errorField";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { requestWorkspaceChangeCheck } from "@/lib/workspaceChangeCheck";
import { startLeavingWorkspace, stopLeavingWorkspace } from "@/lib/workspaceLeaving";
import type { Session, Workspace } from "@/types";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";

/**
 * Leaving a workspace, once the person said they do: the one way of every
 * place that offers it — 위험 구역 of 일반 and of a phone's settings
 * (WorkspaceLeaveRow), and one's own row in 사람 — each asking in its own
 * window first. Nothing asks about the workspace while it is being left, as
 * while one is deleted (lib/workspaceLeaving.ts), and it may be followed
 * again after, as the person may be invited back. A refusal is said: the
 * workspace's only owner is told it keeps them until another is made one,
 * one the identity provider keeps here is told so.
 */
export function useWorkspaceLeaving({ session, workspace, onWorkspaceLeft }: {
  session: Session;
  workspace: Workspace;
  /** The person is out of it: the settings close on the home of another workspace. */
  onWorkspaceLeft: () => Promise<void>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function goOut() {
    try {
      if (workspace.guest) await api.removeWorkspaceGuests(session, workspace.id, [session.user.id]);
      else await api.revokeWorkspaceMember(session, workspace.id, session.user.id);
      return true;
    } catch (reason) {
      const code = errorField(reason, "code");
      if (code === workspaceMembershipErrorCodes.memberConflict) {
        await confirmAction({ message: t("memberOwnerStays"), detail: t("memberOwnerStaysDetail"),
          confirmLabel: t("memberOwnerStaysOk"), cancelLabel: null });
      } else {
        setError(heldRefusalReason(reason) || t(code === workspaceMembershipErrorCodes.memberLeaveManaged ? "memberLeaveManaged" : "memberRemoveFailed"));
      }
      return false;
    }
  }

  async function leave() {
    setBusy(true);
    setError("");
    startLeavingWorkspace(workspace.id);
    let shown = false;
    try {
      if (await goOut()) {
        await onWorkspaceLeft();
        shown = true;
      }
    } catch {
      // They are out, and the list that says so wasn't read: the check below reads it.
    } finally {
      stopLeavingWorkspace(workspace.id);
      setBusy(false);
      // Where the answer was lost, whether they are out is asked too.
      if (!shown) requestWorkspaceChangeCheck();
    }
  }

  return { leave, busy, error };
}
