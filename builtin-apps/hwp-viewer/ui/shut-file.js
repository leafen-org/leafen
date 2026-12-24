// A Hangul file kept shut by a password, on a page: the password is asked for
// in place of the file's pages, with the words and the box the office's own
// editor asks with, and asked again while it isn't the file's. It stays in
// this frame's memory alone: for the studio, which would ask for it in a
// window of its own, and for shutting the file by it again as it is saved.
import { hasKeys, whenGivenKeys } from "./frame-keys.js";

/** The least rhwp shuts a file by, as Hancom Office's own least: one opened by less is read. */
const LEAST = 5;

const made = (kind, what = {}, ...inside) => {
  const element = Object.assign(document.createElement(kind), what);
  element.append(...inside);
  return element;
};

/** Asks in `root` for the password, `wrong` once one given wasn't the file's. */
function askIn(root, say, wrong) {
  return new Promise((give) => {
    const box = made("input", { type: "password", autocomplete: "off", placeholder: say.password });
    box.setAttribute("aria-label", say.password);
    const open = made("button", { className: "save", disabled: true, textContent: say.open });
    const line = made("p", { textContent: wrong ? say.wrong : say.body });
    if (wrong) line.setAttribute("role", "alert");
    const form = made("form", { className: "shut" }, made("h2", { textContent: say.title }), line, box, open);
    box.addEventListener("input", () => { open.disabled = !box.value; });
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      if (box.value) give(box.value);
    });
    root.replaceChildren(form);
    // The keys come to the box as the window shows, or as Leafen gives them back.
    const take = () => { if (form.isConnected) box.focus(); };
    if (hasKeys()) take();
    whenGivenKeys(take);
    addEventListener("focus", (event) => { if (event.target === window && document.activeElement === document.body) setTimeout(take); });
  });
}

/** What rhwp says of a password that isn't the file's, in its own words, or of a way of shutting it doesn't know. */
const isWrong = (error) => String(error).includes("비밀번호가 일치하지 않");
const isUnknown = (error) => /지원하지 않는 암호화 방식|DRM/u.test(String(error));

/**
 * Asks till the file opens by what is given: the file open, its password, and whether that is too short to shut it by
 * again. `waiting` shows that it is being opened.
 */
export async function openShut({ HwpDocument }, bytes, { root, say, waiting }) {
  for (let wrong = false; ; wrong = true) {
    const password = await askIn(root, say, wrong);
    waiting();
    // The words show before the engine takes the moment it needs.
    await new Promise((next) => setTimeout(next, 30));
    try {
      return { doc: HwpDocument.openWithPassword(bytes, password), password, short: password.length < LEAST };
    } catch (error) {
      if (isWrong(error)) continue;
      throw Object.assign(error instanceof Error ? error : new Error(String(error)), isUnknown(error) ? { said: say.unknown } : { unreadable: true });
    }
  }
}

/** Tells the studio the password of the file it is given next (leafen-bridge.js). */
export const tellPassword = (editor, password) => editor.element.contentWindow?.postMessage({ leafenStudio: "password", password }, "*");

/** The file the studio has, shut by its password again: at the change it is at, asked anew where another was made meanwhile. */
export async function shutAgain(editor, format, password) {
  for (let tries = 0; ; tries += 1) {
    const { documentEpoch, changeSeq } = await editor.getSaveProtectionState();
    try {
      return (await editor.exportPasswordProtectedDocument({ schemaVersion: 1, format, password, expectedDocumentEpoch: documentEpoch, expectedChangeSeq: changeSeq })).bytes;
    } catch (error) {
      if (tries >= 9 || error?.code !== "STALE_SAVE_REVISION") throw error;
    }
  }
}
