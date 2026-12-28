// A file kept shut by a password, in a page's frame: the password is asked
// for in place of the file, and again while it isn't the file's own. It stays
// in this frame's memory alone (light-sealed.js). Its box is the one the
// office's own screens ask with.
import { isSealed, unseal, unsealUnasked } from "./light-sealed.js";

const made = (kind, what = {}, ...inside) => {
  const element = Object.assign(document.createElement(kind), what);
  element.append(...inside);
  return element;
};

/**
 * Asks for the password in `root`, over what it has, `wrong` once one given wasn't the file's. `say` has the words (title,
 * body, wrong, password, open); `keys` calls what it is given as the keys come to the frame.
 */
export function askPassword({ root, say, keys = (take) => take() }, wrong = false) {
  return new Promise((give) => {
    const box = made("input", { type: "password", autocomplete: "off", placeholder: say.password });
    box.setAttribute("aria-label", say.password);
    const open = made("button", { type: "button", disabled: true, textContent: say.open });
    const line = made("p", { textContent: wrong ? say.wrong : say.body });
    if (wrong) line.setAttribute("role", "alert");
    // Not a form: a frame that may only run scripts is let submit none.
    const asked = made("div", { className: "lightShut" }, made("h2", { textContent: say.title }), line, box, open);
    const done = () => {
      if (!box.value) return;
      asked.remove();
      give(box.value);
    };
    box.addEventListener("input", () => { open.disabled = !box.value; });
    box.addEventListener("keydown", (event) => { if (event.key === "Enter" && !event.isComposing) done(); });
    open.addEventListener("click", done);
    root.append(asked);
    const take = () => { if (asked.isConnected) box.focus(); };
    keys(take);
    // Safari lets no script put them there before the person has done something in the frame: the first key does, and goes there.
    addEventListener("keydown", (event) => { if (event.isTrusted && document.activeElement === document.body) take(); }, true);
  });
}

/**
 * A Word, Excel or PowerPoint file as it opens: `bytes`, and `seal`, which shuts what became of it by its password again;
 * null where none keeps it. `asked` is told as the password is asked for, and as it was given. One shut in a way that
 * isn't known here fails with what to say of it (`said`).
 */
export async function openShut(kind, bytes, { say, asked = () => undefined, ...where }) {
  if (!isSealed(bytes)) return { bytes, seal: null };
  try {
    const unasked = await unsealUnasked(kind, bytes);
    if (unasked) return unasked;
    for (let wrong = false; ; wrong = true) {
      asked(true);
      const password = await askPassword({ say, ...where }, wrong);
      asked(false);
      try {
        return await unseal(bytes, password);
      } catch (error) {
        if (error?.why !== "wrong") throw error;
      }
    }
  } catch (error) {
    throw error?.why ? Object.assign(error, { said: say.unknown }) : error;
  }
}
