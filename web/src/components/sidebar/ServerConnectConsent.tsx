import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ConfirmCard } from "@/components/ConfirmActionDialog";
import { accountsNamed } from "@/lib/accountsNamed";
import { firstRunStepsLeft, firstRunStepsLeftNow, hearFirstRun, type FirstRunStep } from "@/lib/firstRunSteps";
import { accountsToGive } from "@/lib/givenListKeys";
import { answerConnectRequest, pendingConnectRequest } from "@/lib/switcherLists";
import { useWindowBesideProduct } from "@/lib/windowsBesideProduct";
import type { Session } from "@/types";

function hostOf(origin: string): string {
  try {
    return new URL(origin).host;
  } catch {
    return origin;
  }
}

/**
 * The first run's steps this account still has here, as the server keeps
 * them (lib/firstRunSteps.ts), followed as each is passed: null until known,
 * none where they can't be read.
 */
function useFirstRunStepsLeft(session: Session, asked: boolean): FirstRunStep[] | null {
  const userId = session.user.id;
  const [left, setLeft] = useState<FirstRunStep[] | null>(() => firstRunStepsLeftNow(userId));
  useEffect(() => {
    if (!asked) return undefined;
    let current = true;
    void firstRunStepsLeft(session).then((steps) => { if (current) setLeft(steps); }, () => { if (current) setLeft([]); });
    const stop = hearFirstRun(userId, ({ steps }) => { if (current) setLeft(steps); });
    return () => {
      current = false;
      stop();
    };
  }, [asked, session, userId]);
  return left;
}

/**
 * Another server's page asks to list this account's workspaces: once signed
 * in here, the person allows it — this server's list key goes back to that
 * page, with one of each other account signed in here, every one named — or not. The first run's steps go first: a server set up on the way
 * there (its first setup reached through that page's "다른 서버의 계정
 * 추가") asks where it is reached and how agents connect before anything
 * sends the person back, and the question comes once they are over, done or
 * left for later. Asked first, it sent the person back right after the first
 * setup, and the new server's address and agents steps waited until it was
 * opened again. While it shows, what the product opens by itself waits for
 * the answer (windowsBesideProduct.ts).
 */
export function ServerConnectConsent({ session }: { session: Session }) {
  const { t, i18n } = useTranslation("sidebar");
  const [request] = useState(pendingConnectRequest);
  const [busy, setBusy] = useState(false);
  const stepsLeft = useFirstRunStepsLeft(session, request !== null);
  const asking = request !== null && stepsLeft?.length === 0;
  useWindowBesideProduct(asking);
  const userId = session.user.id;
  const account = useMemo(() => asking && request && userId ? accountsNamed(accountsToGive(request.from), i18n.language) : "",
    [asking, i18n.language, request, userId]);
  if (!request || !asking) return null;
  const host = hostOf(request.from);
  const answer = (allow: boolean) => {
    setBusy(true);
    void answerConnectRequest(session, request, allow);
  };
  // Only an answer closes it: the other server's page waits for one.
  return createPortal((
    <ConfirmCard required busy={busy} message={t("connect.title", { host })}
      detail={t("connect.body", { host, account: account || session.user.email || session.user.name })}
      confirmLabel={t("connect.allow")} cancelLabel={t("connect.deny")}
      markers={{ dialog: { "data-server-connect": request.from }, confirm: { "data-server-connect-allow": "" } }}
      onAnswer={(choice) => answer(choice !== null)} />
  ), document.body);
}
