// An app has its person choose people (pickPeople in the SDK) in this window
// of Leafen's over the app's screen: whom they find is the server's to say, as
// in the drive's share dialog (internal/platform/pick_people.go), and who may
// not use the app is shown dimmed. The app hears of those they chose, by ID and
// name, once they said so — never whom the window listed, nor what was typed in
// it.
//
// Whom to choose for what is the app's to say (title), and stands under
// Leafen's own heading as what the app wrote, by its name.
//
// The whole of it goes by the keyboard: the typing stays in the field while the
// arrows move through the list and Enter chooses, as in any field that
// completes what is typed.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { seen } from "@leafen/shared-web/askedWords";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { initials } from "@leafen/shared-web/initials";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { pressedInApp, saidYes } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { element, ownWords } from "./parts";
import { withNames, wordsIn } from "./words";

/** A person as the app is told of them. */
export type Picked = { id: string; name: string };
type Listed = Picked & { email?: string; photo?: string; you?: boolean; may: boolean };
type Answer = { people: Listed[]; more: boolean; alone: boolean };

/** The most an app has chosen at once, whatever it asks for. */
const pickedMost = 200;
/** How long a pause in the typing is before the server is asked, in milliseconds. */
const typedFor = 120;

/** The most letters of what an app says they are chosen for. */
const titleMost = 80;

/** What an app says people are chosen for, on one line: "" for nothing, undefined for what is no such line. */
export function titleAsked(title: unknown): string | undefined {
  if (title === undefined || title === null) return "";
  const line = typeof title === "string" ? seen(title) : undefined;
  return line === undefined || [...line].length > titleMost ? undefined : line;
}

/** How many people an app's ask lets be chosen: one, unless it says more. */
export const mostAsked = (most: unknown): number => (typeof most === "number" && Number.isFinite(most) ? Math.min(pickedMost, Math.max(1, Math.floor(most))) : 1);

/**
 * Asks the person to choose up to `most` people; answers them, or null where
 * they closed the window or another stands; not_pressed where the app asked
 * without a press of theirs a moment ago.
 */
export async function pickPeople(app: { slug: string; name: string }, most: number, title: string, session: Session, language: string): Promise<Picked[] | null | "not_pressed"> {
  if (!(await pressedInApp())) return "not_pressed";
  if (await windowBusy()) return null;
  const text = wordsIn(language, "pick");
  const many = most > 1;
  const heading = withNames(many ? text.title : text.titleOne, { app: app.name });
  const chosen = new Map<string, Picked>();
  let came: Picked[] | null = null;

  const find = element("input", undefined, "pick-find");
  find.type = "text";
  find.placeholder = text.find;
  find.autocomplete = "off";
  find.spellcheck = false;
  find.enterKeyHint = "done";
  for (const [name, value] of Object.entries({ role: "combobox", "aria-label": text.find, "aria-autocomplete": "list", "aria-expanded": "true", "aria-controls": "pick-list" })) find.setAttribute(name, value);
  const list = element("ul", undefined, "pick-list");
  list.id = "pick-list";
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", heading);
  list.setAttribute("aria-multiselectable", String(many));
  // The app's words alone in an element of their own, apart from whose they are said to be.
  const asks = title ? element("p", undefined, "pick-asks") : undefined;
  if (asks) {
    asks.id = "pick-asks";
    asks.append(element("span", withNames(text.asks, { app: app.name }), "muted"), ownWords(element("span", title)));
    find.setAttribute("aria-describedby", asks.id);
  }
  const said = element("p", text.reading, "muted");
  said.setAttribute("role", "status");
  const chips = element("div", undefined, "pick-chosen");
  const choose = element("button", text.choose, "first");
  const cancel = element("button", text.cancel);
  choose.type = cancel.type = "button";

  let shown: Listed[] = [], active = -1, asked = 0, timer = 0;
  // The words the list is of, whether the arrows chose in it since, and whether Enter waits for the list of those typed now.
  let foundOf: string | null = null, moved = false, enters = false;
  let close = () => {};

  const count = () => {
    choose.disabled = chosen.size === 0;
    choose.textContent = chosen.size > 0 ? withNames(text.chooseCount, { count: String(chosen.size) }) : text.choose;
    chips.hidden = chosen.size === 0;
    chips.replaceChildren(...[...chosen.values()].map((person) => {
      const chip = element("button", undefined, "pick-chip");
      chip.type = "button";
      chip.setAttribute("aria-label", withNames(text.remove, { name: person.name }));
      chip.append(ownWords(element("span", person.name)), element("span", "×"));
      chip.addEventListener("click", () => { toggle(person); find.focus(); });
      return chip;
    }));
    // In a low window they stand in one line (styles.css): the last chosen is in sight.
    chips.scrollLeft = document.dir === "rtl" ? -chips.scrollWidth : chips.scrollWidth;
  };
  const mark = (index: number) => {
    active = index;
    [...list.children].forEach((row, at) => row.classList.toggle("active", at === active));
    const row = list.children[active];
    if (row) {
      find.setAttribute("aria-activedescendant", row.id);
      row.scrollIntoView({ block: "nearest" });
    } else find.removeAttribute("aria-activedescendant");
  };
  const toggle = (person: Picked) => {
    if (chosen.delete(person.id)) { /* let go */ } else if (chosen.size < most) chosen.set(person.id, { id: person.id, name: person.name });
    else said.textContent = withNames(text.most, { count: String(most) });
    for (const row of list.children) row.setAttribute("aria-selected", String(chosen.has((row as HTMLElement).dataset.person ?? "")));
    count();
  };
  const take = (person: Listed | undefined) => {
    if (!person?.may) return;
    if (!many) {
      came = [{ id: person.id, name: person.name }];
      close();
      return;
    }
    toggle(person);
    // The next is looked for from an empty field, as what was typed found this one.
    if (find.value) { find.value = ""; read(); }
  };
  const draw = (answer: Answer) => {
    shown = answer.people;
    list.replaceChildren(...shown.map((person, index) => {
      const row = element("li");
      row.id = `pick-${index}`;
      row.dataset.person = person.id;
      row.setAttribute("role", "option");
      row.setAttribute("aria-selected", String(chosen.has(person.id)));
      if (!person.may) row.setAttribute("aria-disabled", "true");
      const face = element("span", initials(person.name), "pick-face");
      face.setAttribute("aria-hidden", "true");
      if (person.photo) {
        const photo = element("img");
        photo.alt = "";
        photo.addEventListener("load", () => face.replaceChildren(photo), { once: true });
        photo.src = serverPath(person.photo);
      }
      const words = element("span", undefined, "pick-words");
      const name = element("span", undefined, "pick-name");
      name.append(ownWords(element("span", person.name)), ...(person.you ? [element("span", text.you, "muted")] : []));
      const under = person.may ? person.email : [text.cannot, person.email].filter(Boolean).join(" · ");
      words.append(name, ...(under ? [element("span", under, "pick-under muted")] : []));
      row.append(face, words);
      // The field keeps the focus: the arrows go on from here.
      row.addEventListener("mousedown", (event) => event.preventDefault());
      row.addEventListener("click", () => { mark(index); take(person); });
      return row;
    }));
    const others = shown.some((person) => !person.you);
    said.textContent = answer.alone && !others ? text.alone : shown.length === 0 ? text.none : answer.more ? text.more : "";
    mark(shown.findIndex((person) => person.may));
  };
  const read = () => {
    window.clearTimeout(timer);
    const turn = ++asked;
    timer = window.setTimeout(() => {
      const words = find.value.trim();
      void fetchSignedIn(`/a/${app.slug}/_/people?find=${encodeURIComponent(words)}`, {}, session)
        .then(async (response) => {
          if (!response.ok) throw new Error(String(response.status));
          const answer = (await response.json()) as Answer;
          if (turn !== asked) return;
          foundOf = words;
          draw(answer);
          if (enters) take(shown[active]);
          enters = false;
        })
        .catch(() => {
          if (turn !== asked) return;
          enters = false;
          const again = element("button", wordsIn(language, "main").again);
          again.type = "button";
          again.addEventListener("click", () => { said.textContent = text.reading; read(); find.focus(); });
          said.replaceChildren(text.failed, " ", again);
        });
    }, turn === 1 ? 0 : typedFor);
  };
  const move = (by: number) => {
    // Past who can't be chosen, round from the end to the start.
    for (let step = 1; step <= shown.length; step += 1) {
      const at = (active + by * step + shown.length * (step + 1)) % shown.length;
      if (shown[at]?.may) return mark(at);
    }
  };
  find.addEventListener("input", () => {
    moved = enters = false;
    read();
  });
  find.addEventListener("keydown", (event) => {
    if (imeComposing(event)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      moved = true;
      move(event.key === "ArrowDown" ? 1 : -1);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      // With ⌘ or Ctrl it is done choosing.
      if ((event.metaKey || event.ctrlKey) && chosen.size > 0) choose.click();
      // The list still those the letters before found: its first is someone else, and who is meant comes with the next.
      else if (foundOf === find.value.trim() || moved) take(shown[active]);
      else enters = true;
    } else if (event.key === "Backspace" && find.value === "" && chosen.size > 0) {
      toggle([...chosen.values()].at(-1) as Picked);
    }
  });
  await openWindow({ asked: true, language, label: heading, name: { pick: "people" }, first: () => find, draw: (over) => {
    close = () => over.close(true);
    choose.addEventListener("click", () => {
      came = [...chosen.values()];
      over.close(true);
    });
    cancel.addEventListener("click", () => over.close());
    const acts = element("div", undefined, "acts");
    acts.append(...(many ? [choose] : []), cancel);
    over.card.classList.add("pick-window");
    over.card.append(element("h2", heading), ...(asks ? [asks] : []), ...(many ? [element("p", withNames(text.upTo, { count: String(most) }), "muted pick-most")] : []), chips, find, list, said, acts);
    count();
    read();
  } });
  asked += 1;
  window.clearTimeout(timer);
  if (came) saidYes();
  return came;
}
