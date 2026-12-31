import type { TFunction } from "i18next";
import { pushRoute } from "@/lib/router";
import type { Session } from "@/types";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";
import { goesOnInApp, installedAppAddress } from "./actionGoesOn";
import type { PlatformPageApp } from "./platformPageApps";

const QUIET_MS = 800;

/**
 * Runs one of a platform app's actions from a line it adds to Leafen's own
 * menus — a "/" item, a database row's or a page's "…" menu — as the person,
 * telling the app where it was chosen (page, block, row), and says how it
 * went, as a page plugin's line does (appMenuAction.ts): on in the app where
 * the action names a place in it (actionGoesOn.ts). What the action left
 * waiting for the person's answer is answered on the app's own page, which
 * the notice leads to: a line never asks it in the page.
 */
export async function runPlatformAppAction({ session, app, action, label, from, input, t, notice, running, buttons = true }: {
  session: Session;
  app: PlatformPageApp;
  action: string;
  /** The line's name, as the person read it. */
  label: string;
  /** Where it was chosen. */
  from: { page?: string; block?: string; row?: string };
  input: Record<string, unknown>;
  t: TFunction;
  /** `open`, the way to the app's page, where the notice can carry a button. */
  notice(message: string, tone: "default" | "success" | "error", open?: { label: string; onClick(): void }): void;
  /** Shows that the line is still going, until the returned call. */
  running?(message: string): () => void;
  /** Whether the notice can carry a button; where not, its words say where to go. */
  buttons?: boolean;
}): Promise<boolean> {
  let stopRunning: (() => void) | undefined;
  const timer = window.setTimeout(() => {
    const message = t("appPlace.actionRunning", { name: label, app: app.name });
    if (running) stopRunning = running(message);
    else notice(message, "default");
  }, QUIET_MS);
  const finished = () => { window.clearTimeout(timer); stopRunning?.(); };
  // Where the person chose the line, to tell whether they are still there when it ends.
  const chosenAt = window.location.href;
  const where = new URLSearchParams(Object.entries(from).filter((each): each is [string, string] => Boolean(each[1]))).toString();
  let body: { ok?: boolean; error?: string; message?: string; asks?: unknown[]; output?: unknown };
  try {
    const response = await fetchSignedIn(`/a/${app.slug}/_/actions/${action}${where ? `?${where}` : ""}`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(input),
    }, session);
    body = (await response.json().catch(() => ({}))) as typeof body;
  } catch {
    finished();
    notice(t("appHost.unreachable"), "error");
    return false;
  }
  finished();
  const words = { name: label, app: app.name };
  if (body.ok === true) {
    // What waits for the person's answer is on the app's page too, wherever in it they come in.
    if (goesOnInApp({ output: body.output, address: (open) => installedAppAddress(app.slug, open), chosenAt, ...words, t, notice, buttons })) return true;
    if (Array.isArray(body.asks) && body.asks.length > 0) {
      if (buttons) {
        notice(t("appPlace.platformWaits", { app: app.name }), "default",
          { label: t("appPlace.platformAnswer"), onClick: () => pushRoute(`/a/${app.slug}/`) });
      } else notice(t("appPlace.platformWaitsOpen", { app: app.name }), "default");
      return true;
    }
    notice(t("appPlace.actionDone", words), "success");
    return true;
  }
  if (body.error === "app_busy") notice(t("appPlace.platformBusy"), "error");
  else if (body.error === "app_too_slow") notice(t("appPlace.actionTimedOut", words), "error");
  else if (body.error === "app_refused" && body.message?.trim()) notice(t("appPlace.actionRefused", { ...words, reason: body.message.trim() }), "error");
  else notice(t("appPlace.actionFailed", words), "error");
  return false;
}
