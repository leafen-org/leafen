import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { administratorErrorCodes } from "@/administratorWire.generated";
import type { ServerSignInState } from "@/enterpriseSAMLWire.generated";
import { errorField } from "@/lib/errorField";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { pushRoute } from "@/lib/router";
import type { Session } from "@/types";
import { IdentitySSOArrivals } from "./IdentitySSOArrivals";
import { readSSOSnapshot, serverSignInApi } from "./ssoConnectionsApi";
import { listed } from "@/lib/sentenceGap";

/** A place in the server management page's single sign-on section. */
export type ServerSignInPart = "domains" | "saml" | "scim";

/** The server management page's single sign-on section, at a part of it. */
export function serverSignInHref(part?: ServerSignInPart) {
  return part ? `/server/sso?part=${part}` : "/server/sso";
}

// Whether a person reaches the server's single sign-on — its administrator,
// or an administrator of an SSO connection — asked once per sign-in, and
// again (`again`) as the server's settings change: another administrator
// gave them a connection or took it away. Only the server's "not yours"
// answers no; a read that failed is no answer, kept for no one, and the next
// ask reads again (2026-12-12: one failed read showed a connection's
// administrator no page for the rest of the sign-in).
const reach = new Map<string, Promise<boolean>>();

/** Whether the person keeps any of the server's single sign-on, asked once per sign-in or `again`; a failed read rejects. */
export function reachesServerSignIn(session: Session, again = false): Promise<boolean> {
  const key = `${session.user.id}\u0000${session.sessionId ?? session.token}`;
  let answer = again ? undefined : reach.get(key);
  if (!answer) {
    const asked: Promise<boolean> = readSSOSnapshot(session).then(() => true, (cause: unknown) => {
      if (errorField(cause, "code") === administratorErrorCodes.administratorNotFound) return false;
      if (reach.get(key) === asked) reach.delete(key);
      throw cause;
    });
    answer = asked;
    reach.set(key, answer);
  }
  return answer;
}

/** Whether the person reaches the server's single sign-on; null while asked. */
export function useServerSignInReach(session: Session | undefined): boolean | null {
  const [reached, setReached] = useState<boolean | null>(session ? null : false);
  useEffect(() => {
    if (!session) return;
    let live = true;
    // A failed read shows nothing of it here: the next opening asks again.
    reachesServerSignIn(session).then((answer) => { if (live) setReached(answer); }, () => undefined);
    return () => { live = false; };
  }, [session]);
  return reached;
}

/** The server's sign-in as a workspace's owners and identity administrators read it; null while read or not theirs. */
function useServerSignInState(session: Session | undefined, workspaceId: string | undefined, wanted: boolean) {
  const [state, setState] = useState<ServerSignInState | null>(null);
  useEffect(() => {
    if (!session || !workspaceId || !wanted) return;
    const controller = new AbortController();
    serverSignInApi.read(session, workspaceId, controller.signal).then(setState, () => {
      if (!controller.signal.aborted) setState(null);
    });
    return () => controller.abort();
  }, [session, workspaceId, wanted]);
  return [state, setState] as const;
}

/** The read-only words for a part: what the server's sign-in is now. */
function stateWords(part: ServerSignInPart, state: ServerSignInState | null, t: (key: string, options?: Record<string, unknown>) => string) {
  if (part === "domains" || !state) return t("identityServerSignIn.domainsState");
  const on = state.domains.filter((domain) => (part === "saml" ? domain.sso : domain.scim)).map((domain) => domain.domain);
  return on.length ? t(`identityServerSignIn.${part}On`, { domains: listed(on) }) : t(`identityServerSignIn.${part}Off`);
}

/**
 * Where "신원" kept the organization's domains, single sign-on or SCIM: sign-in is
 * the server's, one for every app. Its administrators — the server's and an
 * SSO connection's — find a line leading to that part of the server
 * management page; a workspace's other owners and the organization's
 * identity administrators read what the server's sign-in is now and that
 * the server's administrators keep it. Under single sign-on, those who keep the
 * organization's identity also name the workspace a verified domain's
 * newcomers land in.
 */
export function IdentityServerSignIn({ session, part, title, workspaceId }: {
  session?: Session;
  part: ServerSignInPart;
  title?: string;
  /** The workspace whose settings are open, for the server's sign-in as it reads it. */
  workspaceId?: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const reached = useServerSignInReach(session);
  const [state, setState] = useServerSignInState(session, workspaceId, part !== "domains");
  if (reached === null) return null;
  if (!reached && part !== "domains" && !state) return null;
  const row = reached ? (
    <div className={styles.securityRow} data-identity-server-sign-in={part}>
      <div className={styles.securityInstruction}>
        <strong>{t(`identityServerSignIn.${part}`)}</strong>
        <span>{t("identityServerSignIn.where")}</span>
      </div>
      <button type="button" className={styles.secondaryButton} onClick={() => pushRoute(serverSignInHref(part))}>
        {t("identityServerSignIn.open")}<ArrowUpRightIcon size="small" aria-hidden="true" />
      </button>
    </div>
  ) : (
    <div className={styles.securityRow} data-identity-server-sign-in={part} data-read-only="">
      <div className={styles.securityInstruction}>
        <strong>{stateWords(part, state, t)}</strong>
        <span>{t("identityServerSignIn.keptBy")}</span>
      </div>
    </div>
  );
  const arrivals = part === "saml" && session && workspaceId && state?.canManageArrivals ? (
    <IdentitySSOArrivals session={session} workspaceId={workspaceId} state={state} onChanged={setState} />
  ) : null;
  if (!title) return row;
  return (
    <section className={styles.section} role="region" aria-label={title} data-identity-server-sign-in-section={part}>
      <div className={styles.sectionTitle}>{title}</div>
      {row}
      {arrivals}
    </section>
  );
}
