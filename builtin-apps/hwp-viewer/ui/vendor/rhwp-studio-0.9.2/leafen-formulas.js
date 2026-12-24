// A script of rhwp-studio's page in the Hangul Documents app (the build puts it
// there as leafen-formulas.js, after the bridge). rhwp writes a formula's
// letters, digits and signs in Hancom's own formula fonts, by the private code
// points those have them at, and the studio, which has neither font, drew each
// in a Korean text font instead: a box. Here they are drawn with Leafen's
// formula font (formula-font/), Latin Modern Math answering at those code
// points too, which comes the first time a formula is drawn or the formula
// window opens; and a page's drawing that goes to print as a picture, which
// takes no font of the page's, has it put in (window.leafenFormulas).
(() => {
  const names = ["HyhwpEQ", "HancomEQN", "RHWP Hancom Legacy Equation", "Latin Modern Math"];
  // The engine's word for a font starting with one of them, whatever it names after it.
  const formula = new RegExp(`^(?:(?:italic|bold) )*[\\d.]+px ['"]?(?:${names.join("|")})\\b`, "iu");
  const written = new RegExp(`font-family="[^"]*\\b(?:${names.join("|")})\\b`, "iu");
  const own = Object.getOwnPropertyDescriptor(CanvasRenderingContext2D.prototype, "font");
  const fetched = window.fetch;
  let coming = null, over = false, carried = "";
  const come = () => (coming ??= (async () => {
    const answer = await window.fetch("./fonts/LeafenFormula.woff2");
    if (!answer.ok) throw new Error(`the formula font didn't come (${answer.status})`);
    const bytes = await answer.arrayBuffer();
    const loaded = await Promise.all(names.map((name) => new FontFace(name, bytes.slice(0)).load()));
    for (const face of loaded) document.fonts.add(face);
    const letters = Array.from(new Uint8Array(bytes), (byte) => String.fromCharCode(byte)).join("");
    carried = `<style>@font-face{font-family:"Leafen Formula";src:url(data:font/woff2;base64,${btoa(letters)}) format("woff2")}</style>`;
  })().catch(() => undefined).then(() => {
    over = true;
    // The studio draws its pages again as a font comes.
    document.fonts.dispatchEvent(new Event("loadingdone"));
  }));
  // The studio has its own way with the fonts a canvas is told, put in just before it asks for its engine: this goes before it.
  let taken = false;
  const take = () => {
    if (taken) return;
    taken = true;
    const studio = Object.getOwnPropertyDescriptor(CanvasRenderingContext2D.prototype, "font");
    Object.defineProperty(CanvasRenderingContext2D.prototype, "font", {
      ...studio,
      set(value) {
        if (!formula.test(value) || (over && !carried)) return void studio.set.call(this, value);
        void come();
        // Nothing is seen of the letters till their font is there, a moment later.
        own.set.call(this, over ? value : value.replace(/[\d.]+px/u, "0px"));
      },
    });
  };
  window.fetch = (input, options) => {
    if (String(input?.url ?? input).split(/[?#]/, 1)[0].endsWith(".wasm")) take();
    return fetched.call(window, input, options);
  };
  const watch = () => new MutationObserver(() => {
    if (!coming && document.querySelector(".eq-dialog")) void come();
  }).observe(document.body, { childList: true });
  if (document.body) watch();
  else document.addEventListener("DOMContentLoaded", watch, { once: true });
  window.leafenFormulas = {
    /** A page's drawing with the font in it, once and by its own name, where it writes a formula. */
    async carried(svg) {
      if (!written.test(svg)) return svg;
      await come();
      if (!carried) return svg;
      const named = new RegExp(names.join("|"), "giu");
      return svg.replace(/font-family="[^"]*"/gu, (family) => family.replace(named, "Leafen Formula")).replace(/<svg\b[^>]*>/u, (start) => start + carried);
    },
  };
})();
