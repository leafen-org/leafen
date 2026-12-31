// Hover styles apply where the pointer hovers: under (hover: none) a phone's
// tap counts as a hover, and iOS keeps a tap from pressing anything when the
// hover shows something new — a row's tools, a block's handle — so the first
// tap on an inbox row only showed its tools. Every rule's :hover selectors go
// under @media (hover: hover), next to the rule they came from. A rule already
// written under (hover: none) stays where it is: it is a touch screen's own.
//
// What a touch screen shows of such tools is said in one of two ways:
//
// - The pages say it themselves, in their [data-touch="true"] rules
//   (web/src/lib/screenKind.ts).
// - A service's screens (`tapped`: servicePage.mjs) show what a pointer would
//   have shown where the last tap was, once that tap has pressed
//   (shared-web/src/fingerTaps.ts marks it, data-tapped): the tap presses
//   first, and no tool a finger could reach is out of reach. Only what shows,
//   hides or moves something comes so; a colour alone doesn't, which would
//   stay on what was tapped. There a pointer beside a touch screen (an iPad's
//   trackpad) hovers too.

const HOVERS = /(?:^|[\s(])(?:any-)?hover:\s*(hover|none)/u;
const PAINT = /^(?:background(?:-color|-image)?|color|border-(?:[\w-]+-)?color|text-decoration(?:-[\w-]+)?|box-shadow|outline(?:-[\w-]+)?|fill|stroke|cursor|filter|transition|--[\w-]+)$/u;

/** What a rule's at-rules say of hovering: "hover", "none", or nothing. */
function saidAround(rule) {
  for (let parent = rule.parent; parent; parent = parent.parent) {
    const said = parent.type === "atrule" && HOVERS.exec(parent.params);
    if (said) return said[1];
  }
}

const onTapped = (selector) => selector.replace(/:hover(?![\w-])/gu, "[data-tapped]");
const paintsOnly = (rule) => rule.nodes.every((node) => node.type === "comment" || (node.type === "decl" && PAINT.test(node.prop)));

/** @param {{ tapped?: boolean }} [service] */
export function hoverOnHoverDevices({ tapped = false } = {}) {
  const moved = new WeakSet();
  const hoverers = tapped ? "(any-hover: hover)" : "(hover: hover)";
  const move = (rule, AtRule) => {
    if (moved.has(rule) || !rule.selector.includes(":hover")) return;
    const said = saidAround(rule);
    if (tapped && said === "none") rule.selector = onTapped(rule.selector);
    if (said) return;
    // ":not(:hover)" is what is not hovered, a touch screen's every element too — but where the last tap was.
    const hovering = rule.selectors.filter((selector) => (tapped ? selector : selector.replace(/:not\([^()]*:hover[^()]*\)/gu, "")).includes(":hover"));
    if (!hovering.length) return;
    let after = rule;
    const under = (params, selectors) => {
      const copy = rule.clone({ selectors }), media = new AtRule({ name: "media", params });
      moved.add(copy);
      media.append(copy);
      after.after(media);
      after = media;
    };
    under(hoverers, hovering);
    if (tapped && !paintsOnly(rule)) under("(hover: none)", hovering.map(onTapped));
    const rest = rule.selectors.filter((selector) => !hovering.includes(selector));
    if (rest.length) rule.selectors = rest;
    else rule.remove();
  };
  return {
    postcssPlugin: "leafen-hover-on-hover-devices",
    // The whole sheet as it leaves, after the CSS modules step has made its
    // own changes, so nothing that step brings in ships untransformed.
    OnceExit(root, { AtRule }) {
      root.walkRules((rule) => move(rule, AtRule));
    },
  };
}
hoverOnHoverDevices.postcss = true;
