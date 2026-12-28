import { useEffect, useState } from "react";
import { liveWayAt } from "../../../shared-web/src/liveWay";

/**
 * How live connections go at the server's address, as the server knows it (internal/app/server_address_live.go): with
 * no way it doesn't yet, `byScreens` only by what screens there told it, as it can't reach the address itself.
 */
export type LiveConnections = { address: string; way?: "websockets" | "requests" | "none"; byScreens?: boolean };

// While an address stops them the screen reads again this often, the server looking as it is read, or looks itself.
const READ_AGAIN_MS = 10_000;
const ANSWER_MS = 6_000;

/** Whether the server at an address answers, asked as a page of another address may. */
async function answersAt(address: string): Promise<boolean> {
  try {
    const response = await fetch(`${address}/api/leafen/v1/health`, { cache: "no-store", credentials: "omit", signal: AbortSignal.timeout(ANSWER_MS) });
    return typeof (await response.json() as { dataEpoch?: unknown }).dataEpoch === "string";
  } catch {
    return false;
  }
}

/**
 * How a proxy stops live connections at the server's address, for the screen
 * that shows it, or null: as the server found, or, where it can't tell — many
 * a network keeps a server from its own outside address —, as this browser
 * does, which looks once `ready`; the server hears of it as it looks. While
 * they are stopped it is read again (`readAgain`), so the line about it goes
 * once they are let through.
 */
export function useLiveConnections(known: LiveConnections | undefined, ready: boolean, readAgain?: () => void): LiveConnections | null {
  const [found, setFound] = useState<LiveConnections | null>(null);
  const address = known?.address.replace(/\/+$/u, "") ?? "", way = known?.way;
  const looks = Boolean(address) && ready && (!way || Boolean(known?.byScreens) && way !== "websockets");
  useEffect(() => {
    if (!looks) return undefined;
    let left = false, timer = 0;
    const look = async () => {
      const hidden = document.visibilityState !== "visible";
      const seen = hidden ? "unknown" : await liveWayAt(address, () => answersAt(address));
      if (left) return;
      if (seen !== "unknown") setFound({ address, way: seen });
      if (hidden || seen === "requests" || seen === "none") timer = window.setTimeout(look, READ_AGAIN_MS);
    };
    void look();
    return () => { left = true; window.clearTimeout(timer); };
  }, [address, looks]);
  const here = looks && found?.address === address ? found : way ? { address, way } : null;
  const stopped = here?.way === "requests" || here?.way === "none";
  useEffect(() => {
    if (!stopped || !readAgain) return undefined;
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") readAgain(); }, READ_AGAIN_MS);
    return () => window.clearInterval(timer);
  }, [readAgain, stopped]);
  return stopped ? here : null;
}
