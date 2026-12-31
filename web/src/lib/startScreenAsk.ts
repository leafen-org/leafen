import { AGENT_CONNECT_ASKED } from "../../../shared-web/src/agentConnect";

// What the address of the start screen asks of it after "#": a window over
// it, holding what the address brought. It asks nothing of the server by
// being opened. Each is a place to come back to, so someone who was signed
// out as they opened it finds it after their sign-in (reauthReturnPath.ts).

/** A link another Leafen shared, to import here. */
export const BRING_IN_ASK = "#bring=";

/** What a link gives, to ask for the reviewed list with. */
export const SUBMIT_ASK = "#submit=";

// The last is a service's own way to the window that connects an agent.
const ASKS = [BRING_IN_ASK, SUBMIT_ASK, `#${AGENT_CONNECT_ASKED}=`] as const;

export const asksStartScreen = (hash: string) => ASKS.some((ask) => hash.startsWith(ask) && hash.length > ask.length);
