import { request } from "@/apiTransport";
import type { OIDCConfigurationInput, OIDCProvider, OIDCTrial, OIDCTrialStart, SSOManagementSnapshot } from "@/enterpriseSAMLWire.generated";
import { openServiceSignInWindow } from "@/components/settings/mcpServiceSignIn";
import { isPackagedClient } from "@/lib/packagedClient";
import { openOutsidePage } from "@/lib/outsidePage";
import { signInWindowEnded } from "@/lib/signInWindow";
import type { Session } from "@/types";
import { sendTabOn } from "../../../shared-web/src/tabAhead";

const path = (connectionId: string) => `/admin/sso/connections/${encodeURIComponent(connectionId)}/oidc`;
const send = (method: string, body?: unknown, signal?: AbortSignal): RequestInit =>
  ({ method, signal, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });

/** An SSO connection's OpenID Connect login (organization/enterprise_oidc.go). */
export const connectionOIDCApi = {
  // What a save leaves out stays as the login has it (organization/enterprise_oidc_config.go).
  save: (session: Session, connectionId: string, input: Partial<OIDCConfigurationInput>, signal?: AbortSignal) =>
    request<OIDCProvider>(path(connectionId), send("PUT", input, signal), session),
  setReturnAdded: (session: Session, connectionId: string, added: boolean, signal?: AbortSignal) =>
    request<SSOManagementSnapshot>(`${path(connectionId)}/return`, send("POST", { added }, signal), session),
  beginTrial: (session: Session, connectionId: string) => request<OIDCTrialStart>(`${path(connectionId)}/trials`, send("POST"), session),
  readTrial: (session: Session, connectionId: string, trialId: string) =>
    request<OIDCTrial>(`${path(connectionId)}/trials/${encodeURIComponent(trialId)}`, {}, session),
};

const ASK_MS = 2_000;

/**
 * Tries the login in a window of its own, opened while the press still counts
 * (the app's goes to the system's browser), and answers how it went once its
 * page came back; null when the person left it first.
 */
export async function tryConnectionOIDC(session: Session, connectionId: string, gone: () => boolean): Promise<OIDCTrial | null> {
  const packaged = isPackagedClient();
  const popup = packaged ? null : openServiceSignInWindow();
  let started: OIDCTrialStart;
  try {
    started = await connectionOIDCApi.beginTrial(session, connectionId);
  } catch (failure) {
    popup?.close();
    throw failure;
  }
  const read = () => connectionOIDCApi.readTrial(session, connectionId, started.trialId);
  const ended = async () => (await read()).status !== "waiting";
  if (popup) {
    sendTabOn(popup, started.url);
    await signInWindowEnded(popup, { matches: (word) => word.type === "leafen:oidc-trial" && word.trial === started.trialId, completed: ended });
  } else {
    await openOutsidePage(started.url);
    while (!gone() && Date.now() < started.expiresAt && !await ended()) await new Promise((done) => { setTimeout(done, ASK_MS); });
  }
  const trial = await read();
  return trial.status === "waiting" ? null : trial;
}
