import type { PublicMutationState, PublicMutationTurnedOff, PublicMutationTurnedOffWhat } from "@/publicMutationWire.generated";

/**
 * What keeps a page from being published or shared outside, as its sharing
 * says: each switch that does — the organization's or its teamspace's — and
 * whether the reader changes it. Null while it is allowed.
 */
export type TurnedOff = PublicMutationTurnedOff[] | null;

function turnedOffIn(state: PublicMutationState | null | undefined, what: PublicMutationTurnedOffWhat, allowed: boolean | undefined): TurnedOff {
  return allowed === false ? (state?.turnedOff ?? []).filter((one) => one.what === what) : null;
}

export const publishingOffIn = (state: PublicMutationState | null | undefined) => turnedOffIn(state, "publishing", state?.publishingAllowed);
export const guestsOffIn = (state: PublicMutationState | null | undefined) => turnedOffIn(state, "guests", state?.guestsAllowed);
export const outsideEmailOffIn = (state: PublicMutationState | null | undefined) => turnedOffIn(state, "external_email", state?.externalEmailAllowed);

/** Whether the page has a web link on, its own or that of a page above it — which opens it only while publishing is allowed (webLinkOpens). */
export const webLinkMade = (state: PublicMutationState | null | undefined) => Boolean(state?.webSharingEnabled || state?.inheritedWebLink);

/** Whether a web link opens the page now. */
export const webLinkOpens = (state: PublicMutationState | null | undefined) => state?.publishingAllowed !== false && webLinkMade(state);
