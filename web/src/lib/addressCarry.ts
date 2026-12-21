import { useSyncExternalStore } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import { changesLockedAway, forgetCopiesLeftBehind } from "./accountDeviceCopies";
import { provenAt } from "./addressProof";
import { deviceValuesFragment } from "./browserStorage";
import { dataEpochFor } from "./dataEpoch";
import { readUnsyncedDeviceChangeCount } from "./deviceSignOutData";
import { sendKeptPageText } from "./keptPageTextSend";
import { pagesWithKeptChangesNow } from "./pageTextBehindKeptChanges";
import { noteServerMovedTo, serverPath } from "./serverOrigin";
import { sendKeptTemplateDrafts } from "./templateDraftSend";
import { answeringServer, typedServerAddress } from "./typedServerAddress";
import { letGoOfEndedSignIns, unsentInServices } from "../../../shared-web/src/keptByServices";

// A tab whose address no longer reaches Leafen (addressNotLeafen.ts: a quick
// tunnel's, which changes each time Leafen starts again) goes on at the
// server's new address once its person enters it (2026-12-02: edits typed
// in such a tab stayed in its browser's storage for that address, which the
// new address — another origin — can't read, and a member with no mail or
// passkey had no way back in). The address is checked first: its data's
// epoch (dataEpoch.ts) must be the one this account's copies are of, where
// the device knows one, and it must show it is the server that made this
// tab's sign-in by what no other server can do (addressProof.ts) — the epoch
// is public, so any address can answer with it — and the tab's sign-in goes
// nowhere else. Then the tab's requests and live connections go there (serverOrigin.ts
// noteServerMovedTo; the server opens connections from its earlier
// addresses), what the tab keeps — queued changes, page text and a database
// template's changes — goes as
// it does whenever the server answers again, and once nothing is left the
// tab opens the same page there, signed in with a one-time device code made
// there, as the proper address's band does (ProperAddressOffer.tsx), with how
// this browser shows the app (browserStorage.ts deviceValuesFragment); this
// address keeps the sign-in but no copy of the account's pages, which only
// its old, unreachable server could have refreshed. What
// lies behind the passphrase lock this tab goes on without (online only) can't
// come along, and no other address can open it: that is said before anything
// moves, and entered once more the tab goes on without it (2026-12-13: it
// opened there with the lines typed under the lock left behind, unsaid). Nor
// can what a service beside the pages keeps here unsent (a file changed
// offline), which only that service's own screens send: it is said the same
// way, and stays at this address, where what else the services keep goes.
// Where it can't be read — this browser's store answering no opening of it —
// it is unknown, never none: that is said the same way before anything moves.

export type AddressCarryStage = "checking" | "sending" | "opening";
export type AddressCarryFailure = "address" | "not-leafen" | "plain" | "other-server" | "unproven" | "locked" | "services" | "services-unknown"
  | "unsent" | "failed";
export type AddressCarryState = { stage: AddressCarryStage | null; failure: AddressCarryFailure | null; origin: string };

// How long what the tab keeps may take to reach the new address, looked at this often.
const SEND_WAIT_MS = 120_000;
const SEND_LOOK_MS = 1_500;
const ASK_MS = 10_000;
// How long what the services keep here may take to go before the tab leaves.
const LET_GO_MS = 2_000;

let state: AddressCarryState = { stage: null, failure: null, origin: "" };
const listeners = new Set<() => void>();

function tell(next: AddressCarryState) {
  state = next;
  for (const listener of [...listeners]) listener();
}

/** Follows the carry under way (or failed) in this tab. */
export function useAddressCarry(): AddressCarryState {
  return useSyncExternalStore((listener) => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => state, () => state);
}

// What this tab keeps that the server doesn't have: pages with queued changes, page text and templates' changes; one
// that can't be read now (another tab holds the queue) counts as kept.
async function keptHere(session: Session): Promise<number> {
  const queued = await pagesWithKeptChangesNow();
  return (queued === "every" ? 1 : queued.size) + await readUnsyncedDeviceChangeCount(session).catch(() => 1);
}

const wait = (ms: number) => new Promise<void>((resolve) => { window.setTimeout(resolve, ms); });

/** Carries this tab to the server's new address, as above. */
export async function carryToAddress(session: Session, entered: string): Promise<void> {
  if (state.stage) return;
  const told = state;
  // Read as every field that takes a server's address reads one — a link at
  // it too; without a scheme, https and then http (2026-12-02: a plain
  // server's "127.0.0.1:19030" was asked over https alone and "didn't answer").
  const { origins } = typedServerAddress(entered);
  if (origins.length === 0) {
    tell({ stage: null, failure: "address", origin: "" });
    return;
  }
  tell({ stage: "checking", failure: null, origin: origins[0] ?? "" });
  const found = await answeringServer(origins, ASK_MS);
  if (!("origin" in found) || !found.dataEpoch) {
    // A plain address this page can't reach says so (plainAddress.ts), rather than that Leafen doesn't answer.
    tell({ stage: null, failure: "failure" in found && found.failure === "plain" ? "plain" : "not-leafen", origin: origins[0] ?? "" });
    return;
  }
  const { origin, dataEpoch: epoch } = found;
  const kept = dataEpochFor(session.user.id);
  if (kept && kept !== epoch) {
    tell({ stage: null, failure: "other-server", origin });
    return;
  }
  if (!await provenAt(origin, session)) {
    tell({ stage: null, failure: "unproven", origin });
    return;
  }
  // Told of what can't come along, one thing after the other, the person going on leaves it.
  const left = told.origin === origin ? told.failure : null;
  const servicesTold = left === "services" || left === "services-unknown";
  if (left !== "locked" && !servicesTold && await changesLockedAway(session.user.id)) {
    tell({ stage: null, failure: "locked", origin });
    return;
  }
  if (!servicesTold) {
    // What the services keep here that couldn't be read is unknown (keptByServices.ts unsentInServices), never none.
    const unsent = await unsentInServices(session.user.id).catch(() => null);
    if (unsent !== 0) {
      tell({ stage: null, failure: unsent === null ? "services-unknown" : "services", origin });
      return;
    }
  }
  tell({ stage: "sending", failure: null, origin });
  noteServerMovedTo(origin);
  try {
    // Asked there, the server answers again and what waits here goes (useNativeSyncStatus.ts).
    await fetch(serverPath("/api/leafen/v1/health"), { cache: "no-store", credentials: "omit" }).catch(() => undefined);
    const until = Date.now() + SEND_WAIT_MS;
    for (;;) {
      sendKeptPageText(session);
      sendKeptTemplateDrafts(session);
      if (await keptHere(session) === 0) break;
      if (Date.now() > until) {
        tell({ stage: null, failure: "unsent", origin });
        return;
      }
      await wait(SEND_LOOK_MS);
    }
    tell({ stage: "opening", failure: null, origin });
    const code = await api.createDeviceCode(session);
    const here = `${window.location.pathname}${window.location.search}`;
    const device = deviceValuesFragment();
    // No account signed in here reaches the server at this address any more:
    // what the services keep here goes, and the copies of the account's
    // pages, all of it sent there; the sign-in stays (forgetCopiesLeftBehind).
    await Promise.race([letGoOfEndedSignIns([]).catch(() => undefined), wait(LET_GO_MS)]);
    await Promise.race([forgetCopiesLeftBehind(session.user.id).catch(() => undefined), wait(LET_GO_MS)]);
    window.location.assign(`${origin}/device/${encodeURIComponent(code.code)}?next=${encodeURIComponent(here)}${device ? `#${device}` : ""}`);
  } catch {
    tell({ stage: null, failure: "failed", origin });
  }
}
