import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/api";
import type { AdministratorSettings } from "@/administratorWire.generated";
import { onAccountPreferencesChanged } from "@/lib/accountPreferencesEvents";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { onServerSettingsChanged } from "@/lib/serverSettingsEvents";
import { onUncertainWritesSettled } from "@/lib/uncertainWrites";
import type { Session } from "@/types";

/**
 * Whether the signed-in account administers this server, read with the
 * account's state once per session and again as it changes: its
 * administrators find the server's settings in the settings window, which
 * only they read. An account made an administrator, or one no longer, hears
 * it on its change socket as an administrator hears a setting change, and an
 * administration's route refusing it says the same (lib/serverSettingsEvents.ts):
 * an open window shows or drops the server's sections (2026-12-09: a demoted
 * administrator's window kept them, each saying only to try again).
 */
export function useAdministratorAccess(session: Session | null) {
  const [settings, setSettings] = useState<AdministratorSettings | null>(null);
  // Whether the server has said if the account administers it: until then,
  // no settings says nothing (BackupFailureNotice keeps its band).
  const [known, setKnown] = useState(false);
  // Why the last read failed, until one is answered: a failure is no answer,
  // and a page that waits on it says so (serverAdmin/useServerAdminStart.ts).
  const [failure, setFailure] = useState<unknown>(null);
  const readNow = useRef<() => void>(() => undefined);

  useEffect(() => {
    setKnown(false);
    setFailure(null);
    if (!session) {
      setSettings(null);
      return;
    }
    let cancelled = false;
    let stopRetrying = () => {};
    const read = (keep = false) => {
      api.readAccountState(session).then((state) => state.administrator
        ? api.administratorSettings(session)
        : null).then((loaded) => {
        if (cancelled) return;
        stopRetrying();
        setSettings(loaded);
        setKnown(true);
        setFailure(null);
      }).catch((cause: unknown) => {
        if (cancelled || keep) return;
        setSettings(null);
        setFailure(cause ?? new Error("read failed"));
      });
    };
    readNow.current = () => { setFailure(null); read(); };
    // Reads asked for at once — what a screen missed says the server's
    // settings and the account's preferences changed together — are one read.
    let queued = false;
    const readAgain = () => {
      if (queued) return;
      queued = true;
      queueMicrotask(() => {
        queued = false;
        if (!cancelled) read(true);
      });
    };
    // A change sent without the server's answer may have been taken after
    // all: the settings the window's server sections start from are read
    // again once it answers, keeping what was read if that read fails.
    const stopSettled = onUncertainWritesSettled(readAgain);
    // So are they once they changed elsewhere — an agent, another tab, the
    // command line — and whether the account administers the server at all
    // (lib/serverSettingsEvents.ts); and once the account's own preferences
    // did, which hold the newer version it saw in Updates (updatesSeen.ts).
    const stopServer = onServerSettingsChanged(readAgain, true);
    const stopAccount = onAccountPreferencesChanged(readAgain);
    // Read again until the server answers, or a window opened while it was away
    // goes on without the server's settings.
    stopRetrying = retryWhenServerMayAnswer(() => read());
    read();
    return () => {
      cancelled = true;
      readNow.current = () => undefined;
      stopRetrying();
      stopSettled();
      stopServer();
      stopAccount();
    };
  }, [session]);

  // Read again at once, as a page's way to read again asks.
  const retry = useCallback(() => readNow.current(), []);
  return { settings, setSettings, known, failure, retry };
}
