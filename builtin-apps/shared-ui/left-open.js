// What an app makes of a file a password keeps shut, in a format that no
// password shuts, opens for whoever has it: the person is told so before it
// goes, and nothing goes where they don't go on. Its window is of the class
// "left-open", as each app's style.css draws it.

const made = (kind, what = {}, ...inside) => {
  const element = Object.assign(document.createElement(kind), what);
  element.append(...inside);
  return element;
};

/** Says so in the words of `say` (leftOff, leftOffWhat, cancel, download); answers whether the person goes on. */
export function toldLeftOpen(say) {
  return new Promise((answer) => {
    const window = made("dialog", { className: "left-open" });
    const [cancel, goOn] = [made("button", { type: "button", textContent: say.cancel }), made("button", { type: "submit", className: "save", textContent: say.download })];
    const title = made("h2", { id: "left-open-title", textContent: say.leftOff });
    window.setAttribute("aria-labelledby", title.id);
    window.append(made("form", { method: "dialog" }, title, made("p", { textContent: say.leftOffWhat }), made("div", {}, cancel, goOn)));
    let goes = false;
    goOn.addEventListener("click", () => { goes = true; });
    cancel.addEventListener("click", () => window.close());
    window.addEventListener("close", () => {
      window.remove();
      answer(goes);
    });
    document.body.append(window);
    window.showModal();
    goOn.focus();
  });
}
