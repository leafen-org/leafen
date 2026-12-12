import { useTranslation } from "react-i18next";
import { accessRequestBounds, type WorkspaceMembershipRequestStatus } from "@/accessRequestWire.generated";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { PhoneSheetMenu } from "@/components/shell/PhoneSheet";
import { useClosedForLink } from "@/lib/productWindows";
import type { Session } from "@/types";
import { useMembershipRequestSend } from "./membershipRequestSend";
import styles from "./WorkspaceMembershipRequestSheet.module.css";

/**
 * A guest's request to become a member on a phone: a short white sheet at the screen's foot over the dark shade, with
 * no grip or head, holding the workspace's name over a field for the reason,
 * the blue send and a lined "취소" under it — none of the computer window's
 * picture or lines. The request and the state it keeps are the window's
 * (useMembershipRequestSend); the field takes no focus as it opens, so the
 * keyboard stays down until it is pressed.
 */
export function WorkspaceMembershipRequestSheet({ session, workspaceId, status, onStatus, onClose }: {
  session: Session;
  workspaceId: string;
  status: WorkspaceMembershipRequestStatus;
  onStatus(status: WorkspaceMembershipRequestStatus): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["sidebar", "workspaceSettingsDialog", "common"]);
  const name = useProductPagesSelect((pages) => pages?.workspaces?.find(({ id }) => id === workspaceId)?.name ?? "");
  const { busy, error, message, setMessage, send } = useMembershipRequestSend(session, workspaceId, status, onStatus);
  // A link going to a place here closes it as Escape does (closeWindowsForLink), unless it is sending.
  useClosedForLink(() => { if (!busy) onClose(); });
  const title = name ? t("membershipAskSheetTitle", { workspace: name }) : t("membershipAskTitle");
  return (
    <PhoneSheetMenu label={title} onClose={onClose}>
      <div className={styles.column} data-workspace-membership-request={status.pending ? "pending" : "open"}>
        <h2 className={styles.title}>{title}</h2>
        <textarea className={styles.message} value={message} placeholder={t("membershipAskReason")} aria-label={t("membershipAskReason")}
          maxLength={accessRequestBounds.messageRunes} disabled={busy || status.pending} data-membership-request-message
          onChange={(event) => setMessage(event.target.value)} />
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
        <button type="button" className={styles.send} data-membership-request-send disabled={busy || status.pending}
          onClick={() => void send()}>
          {t(status.pending ? "workspaceSettingsDialog:membershipRequestPending" : "membershipAskSend")}
        </button>
        <button type="button" className={styles.cancel} onClick={onClose}>{t("common:actions.cancel")}</button>
      </div>
    </PhoneSheetMenu>
  );
}
