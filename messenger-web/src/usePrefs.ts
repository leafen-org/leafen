// The reader's preferences, read before anything shows or changes them: null
// until they are — read again in a while when they couldn't be — so no
// screen draws a default as the reader's choice, or writes one over it.
import { useCallback, useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";

export function usePrefs() {
  const [prefs, setPrefs] = useState<Record<string, string> | null>(null);
  const [why, setWhy] = useState("");
  const load = useCallback(async () => {
    const answer = await callMethod("users.prefs.get");
    if (answer.ok) setPrefs(answer.prefs as Record<string, string>);
    setWhy(answer.ok ? "" : answer.error);
  }, []);
  useEffect(() => void load(), [load]);
  useEffect(() => {
    if (!why) return;
    const again = window.setTimeout(() => void load(), 3000);
    return () => window.clearTimeout(again);
  }, [why, load]);
  useLive((event) => {
    if (event.type === "pref_change") setPrefs((now) => now && { ...now, [String(event.name)]: String(event.value ?? "") });
  });
  const put = (name: string, value: string) => setPrefs((now) => now && { ...now, [name]: value });
  return { prefs, why, load, put };
}
