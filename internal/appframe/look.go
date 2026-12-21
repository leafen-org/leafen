package appframe

// Look is Leafen's own script that runs in an app's page before the app's
// own: a page in a frame whose light or dark (color-scheme) isn't the page's
// around it gets a ground of its own laid behind it by the browser, white or
// black, and the ground around it doesn't show through. An app says it draws
// in both ("light dark") and then colors its words as Leafen tells it the
// person reads, but a frame's "light dark" is the device's in Safari, where
// Chrome has it the frame's own: with the two apart, an app's block in a page
// had words for the dark on white, or for the light on black, unreadable.
//
// So the page is put in the one its words are for, as they are drawn:
//   - words the app colors itself say it: the ground is the one the hardest
//     of them to read is read on much better;
//   - words read as well on either (a middling gray alone), those left to
//     the browser and those on a ground the app draws go with either: the
//     look the app marks its page with (data-theme, as Leafen's own samples
//     do once told), or Leafen tells it ({ theme } in what it posts), else
//     the device's, as without this.
//
// An app that says only one is left as it says. One that says nothing is
// light to a browser: it is put in the dark only where its words are light
// and it draws no ground, on the browser's white till then.
var Look = []byte(`// Leafen: this app's page is in the light or dark its words are drawn for.
(() => {
  if (window.parent === window) return;
  const root = document.documentElement, SCHEME = "color-scheme", MOST = 40, SURE = 1.6;
  let told = "", ours = "", settled = false;
  const clear = (color) => /^(transparent|rgba\(.*, 0\))$/.test(color);
  const bare = (each) => { const { backgroundColor, backgroundImage } = getComputedStyle(each); return clear(backgroundColor) && backgroundImage === "none"; };
  const pen = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
  const light = (color) => {
    pen.clearRect(0, 0, 1, 1);
    pen.fillStyle = color;
    pen.fillRect(0, 0, 1, 1);
    const [r, g, b] = [...pen.getImageData(0, 0, 1, 1).data].map((part) => (part / 255) ** 2.2);
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  // The app's words on the page's own ground, not on one of a part of it.
  const words = () => {
    const found = new Set(), walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node && found.size < MOST; node = walk.nextNode()) {
      const each = node.parentElement;
      if (!node.data.trim() || /^(SCRIPT|STYLE|NOSCRIPT|TEMPLATE)$/.test(each.tagName) || !each.getClientRects().length) continue;
      let at = each;
      while (at !== document.body && bare(at)) at = at.parentElement;
      if (at === document.body) found.add(each);
    }
    return [...found];
  };
  const inks = (those) => those.map((each) => light(getComputedStyle(each).color));
  // Whether words of these are for the dark, read on white and on the dark by the hardest of them; null for either.
  const forDark = (those) => {
    const [onLight, onDark] = [1, 0.01].map((ground) => Math.min(...those.map((ink) => (Math.max(ink, ground) + 0.05) / (Math.min(ink, ground) + 0.05))));
    return onDark > onLight * SURE ? true : onLight > onDark * SURE ? false : null;
  };
  const asked = () => /^(light|dark)$/.test(root.dataset.theme ?? "") ? root.dataset.theme : told;
  const wear = (scheme) => (ours = scheme) ? root.style.setProperty(SCHEME, scheme) : root.style.removeProperty(SCHEME);
  const look = () => {
    if (!document.body) return;
    // What the app says itself; a scheme of its own written on the root is the app's, and stays.
    if (ours && root.style.getPropertyValue(SCHEME) === ours) wear("");
    ours = "";
    const said = getComputedStyle(root).colorScheme || "normal";
    const either = said === "normal" ? (document.querySelector('meta[name="color-scheme" i]')?.content ?? "") : said;
    const both = /\blight\b/.test(either) && /\bdark\b/.test(either);
    const through = bare(root) && bare(document.body);
    if (both || (!either.trim() && through)) {
      const those = words();
      settled = settled || those.length > 0;
      let dark = null;
      if (through && those.length) {
        const [inLight, inDark] = ["light", "dark"].map((scheme) => (wear(scheme), inks(those)));
        // The app's own colors, the same in both.
        const own = inLight.filter((ink, n) => Math.abs(ink - inDark[n]) < 0.05);
        if (own.length) dark = forDark(own);
      }
      wear(both ? (dark === null ? asked() : dark ? "dark" : "light") : dark ? "dark" : "");
    }
    changes.takeRecords();
    if (settled) follow();
  };
  const changes = new MutationObserver(look);
  // Once it has words, only what an app's look is written on is followed.
  let following = false;
  const follow = () => {
    if (following) return;
    following = true;
    changes.disconnect();
    for (const each of [root, document.body]) changes.observe(each, { attributes: true });
  };
  changes.observe(document, { subtree: true, childList: true, characterData: true, attributes: true });
  document.addEventListener("load", look, true);
  addEventListener("load", look, { once: true });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", look);
  addEventListener("message", ({ source, data }) => {
    if (source !== window.parent || (data?.theme !== "light" && data?.theme !== "dark") || data.theme === told) return;
    told = data.theme;
    look();
  });
})();
`)
