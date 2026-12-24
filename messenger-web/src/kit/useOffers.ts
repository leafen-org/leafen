// What the workspace's apps offer people: the apps themselves, their
// commands ("/") and their shortcuts, on a message or anywhere; read as the
// apps change.
import { useCallback, useEffect, useState } from "react";

import { sayCant, sayWhy } from "../act";
import { callMethod, list } from "../api";
import type { AppCommand, AppObject, AppShortcut } from "../appsWire.generated";
import { whyWords } from "../FailedLine";
import { useLive } from "../liveBus";
import { unheard } from "../unheard";
import { offerAppSteps } from "../workflow/appSteps";
import type { Words } from "../words";
import { SCREEN } from "./screen";

export type AppLine = AppObject;
export type Offers = {
  apps: AppLine[];
  // An app's, or one of a code channel's agents' (CodeChannel.tsx).
  commands: (Pick<AppCommand, "app_id" | "command"> & Partial<AppCommand>)[];
  shortcuts: AppShortcut[];
  known: boolean;
  why?: string;
};

export const NONE: Offers = { apps: [], commands: [], shortcuts: [], known: false };

export function useOffers(ready: boolean): Offers {
  const [offers, setOffers] = useState<Offers>(NONE);
  const load = useCallback(async () => {
    const answer = await callMethod("apps.list");
    // What couldn't be read leaves what there was.
    if (!answer.ok) return setOffers((now) => ({ ...now, why: answer.error }));
    offerAppSteps(list(answer, "steps") ?? []);
    setOffers({ apps: list(answer, "apps") ?? [], commands: list(answer, "commands") ?? [], shortcuts: list(answer, "shortcuts") ?? [], known: true });
  }, []);
  useEffect(() => {
    if (ready) void load();
  }, [ready, load]);
  useLive((event) => {
    if (ready && (event.type === "apps_changed" || unheard(event, /^apps_changed$/))) void load();
  });
  return offers;
}

/** An app's command run where it was written: why it couldn't be. */
export async function runCommand(command: string, text: string, channel: string): Promise<string | null> {
  const answer = await callMethod("apps.commands.run", { command, text, channel, screen: SCREEN });
  return answer.ok ? null : answer.error;
}

/** A shortcut picked, on a message or anywhere; one that didn't go is said at
 * the corner, with a way to try again where its app was off or silent. */
export async function runShortcut(t: Words, shortcut: { app_id: string; callback_id: string }, at: Record<string, string> = {}): Promise<void> {
  const answer = await callMethod("apps.shortcuts.run", { app_id: shortcut.app_id, callback_id: shortcut.callback_id, ...at, screen: SCREEN });
  if (answer.ok) return;
  const silent = answer.error === "app_not_listening" || answer.error === "app_did_not_answer";
  if (silent) sayCant(whyWords(t, answer.error), () => void runShortcut(t, shortcut, at));
  else sayWhy(answer.error);
}
