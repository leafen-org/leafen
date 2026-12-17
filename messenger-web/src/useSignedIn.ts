// Who reads the messenger, read once as it opens (auth.test): kept for the
// things kept on this device, their skin tone read, and then the workspace;
// a server that can't say says it's down.
import { useEffect } from "react";

import { callMethod } from "./api";
import { loadSkinTone } from "./emoji";
import type { Person } from "./Frame";
import { keepFor } from "./kept";
import type { Phase } from "./useWorkspace";

export function useSignedIn(o: { setMe: (me: Person) => void; setPhase: (phase: Phase) => void; loadWorkspace: () => Promise<void> }) {
  const { setMe, setPhase, loadWorkspace } = o;
  useEffect(() => {
    let alive = true;
    callMethod("auth.test")
      .then((answer) => {
        if (!alive) return;
        if (!answer.ok) {
          setPhase("down");
          return;
        }
        keepFor(String(answer.user_id ?? ""));
        setMe({ id: String(answer.user_id ?? ""), name: String(answer.user ?? ""), me: true });
        void loadSkinTone();
        return loadWorkspace();
      })
      .catch(() => alive && setPhase("down"));
    return () => {
      alive = false;
    };
  }, [loadWorkspace]);
}
