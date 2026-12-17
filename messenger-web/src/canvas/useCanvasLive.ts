// A canvas's shared document on this screen, kept with the server over a
// connection of its own (canvases.connect gives its address and a one-use
// ticket). It comes back by itself, with a new ticket and what the reader
// may do by then; what was written while it was down goes as it does.
import { useEffect, useState } from "react";
import { WebsocketProvider } from "y-websocket";
import * as Y from "yjs";

import { callMethod, socketHere } from "../api";
import { onLeaving } from "../leaving";
import { broadcast } from "../liveBus";

export type Access = "read" | "write" | "owner";
export type CanvasLive = {
  doc: Y.Doc;
  provider: WebsocketProvider;
  access: Access;
  // Whether the line is up; what was written stays here until it is.
  up: boolean;
};

// How the server ends a connection whose person's access changed.
const ACCESS_CHANGED = 4003;
// How it ends one whose edit it couldn't take, or that sent more at once
// than it takes: sent again with the next connection, it would end that too.
const REFUSED = [4400, 1009];

export function useCanvasLive(id: string): { live: CanvasLive | null; why: string; again: () => void } {
  const [live, setLive] = useState<CanvasLive | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let alive = true;
    let timer = 0;
    let waits = 0;
    let doc = new Y.Doc();
    let provider: WebsocketProvider | null = null;
    setLive(null);
    setWhy("");
    // Anew from nothing when what the reader may do changed: a reader's
    // document may hold what the server never took.
    // Whether something written here hasn't gone: written while the line was down.
    let unsent = false;
    const off = onLeaving(() => !unsent);
    const start = async (fresh = false): Promise<void> => {
      const answer = await callMethod("canvases.connect", { canvas_id: id });
      if (!alive) return;
      if (!answer.ok) {
        if (answer.error === "canvas_not_found") {
          provider?.destroy();
          provider = null;
          setLive(null);
          setWhy(answer.error);
          return;
        }
        if (!provider) setWhy(answer.error);
        return later();
      }
      const access = answer.access as Access;
      if (fresh && provider) {
        provider.destroy();
        provider = null;
        doc = new Y.Doc();
      }
      if (!provider) {
        const made = new WebsocketProvider(socketHere(String(answer.url)).href, String(answer.room), doc, { connect: false, disableBc: true, params: { ticket: String(answer.ticket) } });
        provider = made;
        const held = doc;
        unsent = false;
        held.on("update", (_update: Uint8Array, origin: unknown) => {
          if (origin !== made && !(made.wsconnected && made.synced)) unsent = true;
        });
        // Each connection needs a ticket of its own: this one ended, another
        // is asked for rather than the same address tried again.
        made.on("connection-close", (event: CloseEvent | null) => {
          if (made !== provider || !alive) return;
          made.shouldConnect = false;
          setLive((now) => now && { ...now, up: false });
          // One that doesn't come at all is said, while it goes on trying.
          if (!made.synced && waits >= 2) setWhy("network");
          const refused = REFUSED.includes(event?.code ?? 0);
          if (refused) broadcast({ type: "refused", why: "canvas_edit_refused" });
          later(refused || event?.code === ACCESS_CHANGED);
        });
        made.on("sync", (synced: boolean) => {
          if (!synced || made !== provider || !alive) return;
          waits = 0;
          unsent = false;
          setWhy("");
          setLive({ doc: held, provider: made, access, up: true });
        });
      } else {
        provider.params = { ticket: String(answer.ticket) };
        setLive((now) => now && { ...now, access });
      }
      provider.connect();
    };
    const later = (fresh = false) => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => void start(fresh), fresh ? 0 : Math.min(1000 * 2 ** waits++, 30_000));
    };
    void start();
    return () => {
      alive = false;
      window.clearTimeout(timer);
      off();
      provider?.destroy();
    };
  }, [id, turn]);
  return { live, why, again: () => setTurn((n) => n + 1) };
}
