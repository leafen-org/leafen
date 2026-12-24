// Whether this page can be given the microphone, the camera or the screen at
// all. A browser gives them at an https address, or this computer's own, and
// at a plain http address on the network to no page, whatever a person
// allows: there each place that would ask for one says so (huddleNeedsHttps)
// rather than that the browser's settings are to be looked at.
export const devicesClosed = (): boolean => !window.isSecureContext || !navigator.mediaDevices;
