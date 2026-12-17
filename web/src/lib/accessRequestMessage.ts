import { accessRequestBounds } from "@/accessRequestWire.generated";

/**
 * An invitation's message as a request an owner decides carries it: a request
 * keeps fewer characters than an invitation, so a longer one ends in "…"
 * there.
 */
export function accessRequestMessage(message: string) {
  const letters = [...message.trim()], most = accessRequestBounds.messageRunes;
  return letters.length > most ? `${letters.slice(0, most - 1).join("")}…` : letters.join("");
}
