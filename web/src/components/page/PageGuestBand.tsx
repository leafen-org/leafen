import { useState } from "react";
import { useTranslation } from "react-i18next";
import { X } from "@/icons/leafen";
import { personValue, storePersonValue } from "@/lib/browserStorage";
import { useWorkspaceGuest } from "@/lib/pageReaderChrome";
import type { Session } from "@/types";
import { useProductPagesSelect } from "../product/productPagesStore";
import { useSidebarLayout } from "../shell/AppShell";
import { useWorkspaceMembershipAsk } from "../sidebar/WorkspaceMembershipRequest";
import styles from "./PageGuestBand.module.css";

const AWAY = "page-guest-band-away";

/**
 * A guest's band at the head of a page: first in what the page scrolls, so
 * it goes up with the page, where the workspace takes the guest's request
 * to become a member. Its words say the reader is a guest — on a wider
 * screen, of which workspace — its button opens the window that asks (the
 * sidebar's "새로" opens the same), and its "×" puts it away in that
 * workspace for the person on this browser. A page opened beside or over
 * another on a wider screen (a database row's side or center view) has none:
 * the page under it carries the band.
 */
export function PageGuestBand({ session, workspaceId, peek = false }: { session: Session; workspaceId: string; peek?: boolean }) {
  const { t } = useTranslation(["sidebar", "common"]);
  const { phone } = useSidebarLayout(true);
  const guest = useWorkspaceGuest(workspaceId);
  const workspace = useProductPagesSelect((pages) => pages?.workspaces?.find(({ id }) => id === workspaceId)?.name ?? "");
  const place = { userId: session.user.id, part: workspaceId };
  const [, setPutAway] = useState(0);
  const away = personValue(AWAY, place) === "1";
  const shown = guest && !away && (phone || !peek);
  const ask = useWorkspaceMembershipAsk(session, shown ? workspaceId : null);
  // One who only reads a page by its web link is no guest, one taken out among them.
  if (!ask.asks || !ask.guest) return ask.dialog;
  return (
    <>
      <div className={styles.band} data-page-guest-band data-phone={phone ? "true" : undefined}>
        <p className={styles.words}>{phone || !workspace ? t("membershipAskBand") : t("membershipAskBandNamed", { workspace })}</p>
        <button type="button" className={styles.ask} aria-haspopup="dialog" onClick={ask.open}>
          {t("membershipAskBandSend")}
        </button>
        <button type="button" className={styles.close} aria-label={t("common:actions.close")}
          onClick={() => { storePersonValue(AWAY, "1", place); setPutAway((count) => count + 1); }}>
          <X size="micro" aria-hidden="true" />
        </button>
      </div>
      {ask.dialog}
    </>
  );
}
