package appframe

// Drawn is Leafen's own script that runs first in an app's page, after the
// others: the page around a frame sees nothing of what is drawn in it, so it
// is told once the app's page has something to see in its own styles — words,
// a picture, a canvas, a control, a box with a ground or a border of its own,
// in the page or in the open shadow trees its elements draw themselves in —,
// as { leafen: "drawn" }, and at once that it will be, as { leafen: "draws" },
// by which the page around knows to wait for it. The line that the app opens
// stands over its frame till then (shared-web/src/frameReveal.ts), not only
// till its page has come: an app that asks its worker for what it shows drew
// nothing for a while after.
//
// It looks at the page itself as it changes, not at the browser's word that
// it was painted: a frame nothing is seen of yet, as this one is till then,
// changes nothing on the screen, and Chrome said it was painted only once
// something else did, seconds later. A shadow tree is told of by no change of
// the page's, nor a ground a rule gives later, so it looks now and then too,
// for as long as the page around may wait.
//
// Words count only where they take room on the screen and are not hidden: a
// page the browser has not laid out yet — a sandboxed frame in Chrome runs in
// a process of its own and is laid out later — gives the source of its inline
// scripts and styles, and the words of its <noscript>, as its text. Such a
// page is looked at again as the browser gives it its size and draws its
// first picture.
var Drawn = []byte(`// Leafen: the page around this app's is told once something of it is drawn.
(() => {
  if (window.parent === window) return;
  const tell = (leafen) => { try { window.parent.postMessage({ leafen }, "*"); } catch {} };
  tell("draws");
  let whole = document.readyState === "complete", waiting = 0, looks = 0, told = false;
  const pictured = "img,svg,canvas,video,audio,iframe,object,embed,input,button,select,textarea";
  const seen = new WeakSet();
  // The page, and the open shadow trees in it.
  const trees = () => {
    const all = [document];
    for (const tree of all) {
      if (!seen.has(tree)) {
        seen.add(tree);
        changes.observe(tree, { subtree: true, childList: true, characterData: true, attributes: true });
      }
      for (const each of tree.querySelectorAll("*")) if (each.shadowRoot) all.push(each.shadowRoot);
    }
    return all;
  };
  // One that applies nowhere is waited for by nothing — one a style stands in for (Handed), which being asked for its sheet would bring back.
  const dressed = (all) => whole || all.every((tree) => [...tree.querySelectorAll('link[rel~="stylesheet"]:not([media="not all"])')].every((sheet) => sheet.sheet || sheet.disabled));
  const colored = (color) => color !== "transparent" && !/^rgba\(.*, 0\)$|\/ 0\)$/.test(color);
  const boxed = (style) => colored(style.backgroundColor) || style.backgroundImage !== "none" ||
    ["Top", "Right", "Bottom", "Left"].some((side) => parseFloat(style["border" + side + "Width"]) > 0 && colored(style["border" + side + "Color"]));
  const sized = ({ width, height }) => width > 0 && height > 0;
  // Not hidden by its own or an outer element's visibility or opacity, where the browser can tell.
  const unhidden = (each) => each.checkVisibility?.({ visibilityProperty: true, opacityProperty: true, checkVisibilityCSS: true, checkOpacity: true }) ?? true;
  const worded = (node) => {
    if (node.nodeType !== 3 || node.data.trim() === "") return false;
    const range = document.createRange();
    range.selectNodeContents(node);
    return sized(range.getBoundingClientRect()) && unhidden(node.parentElement ?? node.parentNode.host);
  };
  const shows = (each) => {
    if (each === document.documentElement || each === document.body || document.head?.contains(each)) return false;
    if ([...each.childNodes].some(worded)) return true;
    const box = each.getBoundingClientRect();
    if (!sized(box) || !unhidden(each)) return false;
    if (each.matches(pictured)) return true;
    // What covers the whole screen is the ground that things are drawn on.
    return !(box.width >= innerWidth && box.height >= innerHeight) && boxed(getComputedStyle(each));
  };
  // Words right in the page's body or in a shadow tree, and every element.
  const something = (all) => Boolean(document.body) &&
    all.some((tree) => [...(tree === document ? document.body : tree).childNodes].some(worded) || [...tree.querySelectorAll("*")].some(shows));
  const end = () => {
    changes.disconnect();
    clearInterval(again);
    document.removeEventListener("load", later, true);
    removeEventListener("resize", later);
  };
  const look = () => {
    waiting = 0;
    if (told) return;
    const all = trees();
    if (!dressed(all) || !something(all)) return;
    told = true;
    end();
    tell("drawn");
  };
  const later = () => { waiting ||= setTimeout(look); };
  const changes = new MutationObserver(later);
  const again = setInterval(() => { if ((looks += 1) > 120) end(); else look(); }, 100);
  trees();
  requestAnimationFrame(later);
  addEventListener("resize", later);
  // A style sheet or a picture come, and the page whole with what failed of it.
  document.addEventListener("load", later, true);
  addEventListener("load", () => { whole = true; later(); }, { once: true });
})();
`)
