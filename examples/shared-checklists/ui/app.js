// The screen: the lists, each line to tick, and by each list a button that
// shares it (share in leafen.js), where this Leafen shares and the person
// manages the app.
import { context, fileURL, on, run, share, words } from "./leafen.js";

const problem = document.getElementById("problem");
const form = document.getElementById("add");
const [say, { can }] = await Promise.all([words(), context]);
for (const part of document.querySelectorAll("[data-say]")) part.textContent = say(part.dataset.say);
for (const field of document.querySelectorAll("[data-say-label]")) field.placeholder = field.ariaLabel = say(field.dataset.sayLabel);

const made = (tag, more = {}) => Object.assign(document.createElement(tag), more);

/** Does it, says what went wrong, and draws what is there now. */
async function does(work) {
  problem.textContent = "";
  try {
    await work();
    await draw();
  } catch (error) {
    problem.textContent = error.message;
  }
}

function button(word, press) {
  const drawn = made("button", { type: "button", textContent: say(word) });
  drawn.addEventListener("click", press);
  return drawn;
}

async function draw() {
  const { lists, manages } = await run("lists");
  document.getElementById("lists").replaceChildren(...lists.map((list) => {
    const drawn = made("section", { id: list.id }), lines = made("ul");
    lines.append(...list.items.map((item, at) => {
      const line = made("li"), label = made("label"), box = made("input", { type: "checkbox", checked: item.ticked === true });
      box.addEventListener("change", () => does(() => run("tick", { list: list.id, at, on: box.checked })));
      label.append(box, " ", item.text);
      line.append(label);
      return line;
    }));
    drawn.append(made("h2", { textContent: list.title }), lines);
    if (list.shown) {
      const picture = made("img", { alt: "" });
      fileURL(list.shown).then((url) => { picture.src = url; }, () => picture.remove());
      drawn.append(picture);
    }
    // Leafen's own window makes the link: the app is told nothing of it.
    if (can.share && manages) drawn.append(button("share", () => share("checklist", list.id).catch((error) => { problem.textContent = error.message; })));
    drawn.append(button("remove", () => does(() => run("remove", { id: list.id }))));
    return drawn;
  }));
}

form.addEventListener("submit", (event) => {
  event.preventDefault();
  void does(async () => {
    const items = form.elements.lines.value.split(",").map((text) => ({ text: text.trim(), who: "" })).filter(({ text }) => text);
    await run("save", { title: form.elements.title.value, items });
    form.reset();
  });
});

on("open", ({ open }) => document.getElementById(open)?.scrollIntoView());
const look = ({ theme }) => { document.documentElement.dataset.theme = theme ?? "light"; };
context.then(look);
on("context", look);
draw().catch((error) => { problem.textContent = error.message; });
