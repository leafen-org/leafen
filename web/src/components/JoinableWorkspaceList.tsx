import type { Ref } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { WorkspaceIconGlyph, workspaceIconLetter } from "@/components/page/PageIcon";
import { i18next } from "@/i18n";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import type { JoinableWorkspace, WorkspaceOffer } from "@/lib/workspaceAllowedEmailDomains";
import styles from "./JoinableWorkspaceList.module.css";

/**
 * Why joining one was refused, with what is open to the person now: one closed to their email's domain meanwhile is said to
 * be, and is gone from the list. `stands`: whatever is done here changes nothing, as on a server that doesn't add members.
 */
export async function workspaceJoinRefusal(error: unknown, workspaceId: string, readOffer: () => Promise<WorkspaceOffer>) {
  const offer = await readOffer().catch(() => null);
  if (error instanceof LeafenApiError && error.code === "LEAFEN_WORKSPACE_MEMBER_ADD_DISABLED") {
    return { said: i18next.t("workspaceCreateDialog:join.disabled"), stands: true, offer };
  }
  const closed = offer !== null && !offer.workspaces.some((item) => item.id === workspaceId);
  return { said: closed ? i18next.t("workspaceCreateDialog:join.closed") : heldRefusalReason(error) || i18next.t("workspaceCreateDialog:join.failed"), stands: closed, offer };
}

/**
 * The workspaces open to the person's email domain, each joined by a press: on the start of someone in none and in the
 * window that makes or joins one. `leads`: joining is what they came for, and its buttons are the blue ones.
 */
export function JoinableWorkspaceList({ workspaces, joining, disabled, leads = false, firstRef, onJoin }: {
  workspaces: JoinableWorkspace[];
  joining: string | null;
  disabled: boolean;
  leads?: boolean;
  firstRef?: Ref<HTMLButtonElement>;
  onJoin: (workspaceId: string) => void;
}) {
  const { t } = useTranslation("workspaceCreateDialog");
  return (
    <ul className={styles.list} data-joinable-workspaces>
      {workspaces.map((item, index) => (
        <li key={item.id} className={styles.row} data-joinable-workspace={item.id}>
          <WorkspaceIconGlyph icon={item.icon} size={22} emojiBox={22} fallback={workspaceIconLetter(item.name)} />
          <span className={styles.text}>
            <strong>{item.name}</strong>
            <span>{t("join.members", { count: item.members })}</span>
          </span>
          <button ref={index === 0 ? firstRef : undefined} type="button" className={leads ? styles.lead : styles.join} disabled={disabled}
            onClick={() => onJoin(item.id)}>
            {joining === item.id ? t("join.joining") : t("join.join")}
          </button>
        </li>
      ))}
    </ul>
  );
}
