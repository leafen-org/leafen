/**
 * What the Mac and iPhone apps say when the system doesn't let the app have
 * the location: the Mac app's WebKit (desktop/geolocation_darwin.m) says so
 * as a position it couldn't find, since a refusal would hold for the page's
 * life and keep the location off after it is turned on in the system's
 * settings; the iPhone app says it in the same words.
 */
const APP_REFUSED = "leafen: location not allowed";

/** Whether no position came because the system doesn't let the app have the location: a refusal, whatever number it came with. */
export const systemRefusedLocation = (failure: { message?: string } | null | undefined): boolean => failure?.message === APP_REFUSED;
