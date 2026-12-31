// Package appframe is what Leafen puts in an installed app's pages, which
// run in a sealed frame with no origin: the app platform's apps
// (internal/platform) and the page plugins (internal/app) alike. It keeps to
// the standard library.
package appframe

import "regexp"

// NoWebRTC is Leafen's own script that runs first in an app's page: browsers
// have no policy that turns peer connections off in a frame, and one reaches
// past the frame's connect-src. It removes them, and the frames of the
// page's own making, whose code would have them — frames the app makes are
// of another origin to it in its sandbox. Every page of the platform's apps
// has it, and every page of a page plugin that didn't declare WebRTC.
var NoWebRTC = []byte(`// Leafen: this app's pages have no WebRTC (a page plugin that needs it declares realtime.webrtc).
(` + noPeers + `)();
`)

// noPeers is what it does, for a page they are taken from while it is open as well (Narrow).
const noPeers = `() => {
  const names = ["RTCPeerConnection", "webkitRTCPeerConnection", "RTCDataChannel", "RTCRtpSender", "RTCRtpReceiver",
    "RTCRtpTransceiver", "RTCIceCandidate", "RTCSessionDescription", "RTCDtlsTransport", "RTCIceTransport", "RTCSctpTransport"];
  for (const name of names) {
    try { Object.defineProperty(window, name, { value: undefined, writable: false, configurable: false }); } catch {}
  }
  // A frame of the page's own making (srcdoc, blank, data or blob) would run
  // the app's code with peer connections; frames that load an address stay —
  // the app's own pages among them, which run this script too.
  const local = (frame) => frame.hasAttribute("srcdoc") || !/^https?:/i.test(frame.src || frame.data || "");
  const watch = (node) => {
    if (node instanceof HTMLIFrameElement || node instanceof HTMLObjectElement || node instanceof HTMLEmbedElement) {
      if (local(node)) node.remove();
      return;
    }
    if (node.querySelectorAll) node.querySelectorAll("iframe, object, embed").forEach(watch);
  };
  new MutationObserver((records) => records.forEach((record) => {
    if (record.type === "attributes") watch(record.target);
    else record.addedNodes.forEach(watch);
  })).observe(document, { childList: true, subtree: true, attributes: true, attributeFilter: ["src", "srcdoc", "data"] });
}`

var (
	headTag = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)
	doctype = regexp.MustCompile(`(?i)^\s*<!doctype[^>]*>`)
)

// WithFirstScript puts the script at address first in an app's page, after
// those given to be written in the page itself.
func WithFirstScript(page []byte, address string, written ...[]byte) []byte {
	return putFirst(page, append(asWritten(written), `<script src="`+address+`"></script>`...))
}

// WithWritten puts the scripts given first in a page, written in it.
func WithWritten(page []byte, scripts ...[]byte) []byte {
	return putFirst(page, asWritten(scripts))
}

func asWritten(scripts [][]byte) []byte {
	tags := []byte{}
	for _, script := range scripts {
		tags = append(append(append(tags, "<script>"...), script...), "</script>"...)
	}
	return tags
}

// putFirst puts tags first in a page's head.
func putFirst(page, tags []byte) []byte {
	at := 0
	if place := headTag.FindIndex(page); place != nil {
		at = place[1]
	} else if place := doctype.FindIndex(page); place != nil {
		at = place[1]
	}
	return append(append(append([]byte{}, page[:at]...), tags...), page[at:]...)
}
