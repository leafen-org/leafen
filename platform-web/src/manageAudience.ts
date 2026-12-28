// Who may use the app, in the window of its management (manage.ts): every
// account, guests too, or some — people and the company's groups its manager
// finds here. Those chosen are saved together, at least one, so that no
// choice opens the app to everyone unsaid; whoever manages it can always use
// it.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { part, press, problemLine, type Group, type Managing, type Person } from "./manage";
import { element, ownWords, refusalOf } from "./parts";
import { withNames } from "./words";

/** How long a pause in the typing is before the server is asked, in milliseconds. */
const typedFor = 150;

type Choices = { people: Person[]; groups: Group[]; more: boolean; alone: boolean };

export async function readChoices({ app, session }: Pick<Managing, "app" | "session">, find: string): Promise<Choices> {
  const response = await fetchSignedIn(`/a/_platform/api/managed/choices?${new URLSearchParams({ app: app.id, find })}`, {}, session);
  if (!response.ok) throw await refusalOf(response);
  return (await response.json()) as Choices;
}

/** A field that finds people, and with groups the company's, each found a button that chooses it. */
export function finder(managing: Managing, { groups, label, except, choose }: {
  groups: boolean; label: string; except: () => string[]; choose: (found: { person?: Person; group?: Group }) => void;
}): { field: HTMLInputElement; box: HTMLElement } {
  const { text } = managing;
  const field = element("input", undefined, "pick-find");
  field.type = "text";
  field.placeholder = label;
  field.autocomplete = "off";
  field.spellcheck = false;
  field.setAttribute("aria-label", label);
  const list = element("ul", undefined, "manage-found");
  const said = element("p", "", "muted");
  said.setAttribute("role", "status");
  let turn = 0, timer = 0;
  const show = (answer: Choices) => {
    const out = new Set(except());
    const found = [
      ...(groups ? answer.groups.filter((group) => !out.has(group.id)).map((group) => ({ group, name: group.name, under: text.group })) : []),
      ...answer.people.filter((person) => !out.has(person.userId)).map((person) => ({ person, name: person.name || person.email, under: person.email })),
    ];
    list.replaceChildren(...found.map((each) => {
      const row = element("li"), button = press("");
      button.append(ownWords(element("span", each.name)), element("span", each.under, "muted"));
      button.addEventListener("click", () => { choose(each); });
      row.append(button);
      return row;
    }));
    said.textContent = found.length ? answer.more ? text.findMore : "" : answer.alone ? text.findAlone : text.findNone;
  };
  const read = () => {
    window.clearTimeout(timer);
    const mine = ++turn;
    timer = window.setTimeout(() => {
      void readChoices(managing, field.value.trim()).then((answer) => { if (mine === turn) show(answer); }, () => { if (mine === turn) said.textContent = text.findFailed; });
    }, mine === 1 ? 0 : typedFor);
  };
  field.addEventListener("input", read);
  field.addEventListener("focus", () => { if (!turn) read(); });
  const box = element("div", undefined, "manage-finder");
  box.append(field, list, said);
  return { field, box };
}

export function audienceSection(managing: Managing): HTMLElement {
  const { app, text } = managing;
  const problem = problemLine();
  let of = app.who.of;
  let people = [...(app.who.people ?? [])], groups = [...app.groups];
  const save = press(text.save, "first"), undo = press(text.cancel);
  const acts = element("div", undefined, "manage-acts");
  acts.append(save, undo);
  const chosen = element("div", undefined, "pick-chosen");
  const some = element("div", undefined, "manage-some");
  const changed = () => of !== app.who.of || of === "some" && JSON.stringify([people.map((each) => each.userId).sort(), groups.map((each) => each.id).sort()])
    !== JSON.stringify([(app.who.people ?? []).map((each) => each.userId).sort(), app.groups.map((each) => each.id).sort()]);
  const chip = (name: string, remove: () => void) => {
    const button = press("", "pick-chip");
    button.setAttribute("aria-label", withNames(text.remove, { name }));
    button.append(ownWords(element("span", name)), element("span", "×"));
    button.addEventListener("click", () => { remove(); show(); field.focus(); });
    return button;
  };
  const show = () => {
    some.hidden = of !== "some";
    acts.hidden = !changed();
    acts.toggleAttribute("data-unsaved", changed());
    chosen.hidden = !people.length && !groups.length;
    chosen.replaceChildren(...people.map((each) => chip(each.name || each.email, () => { people = people.filter((other) => other !== each); })),
      ...groups.map((each) => chip(withNames(text.groupNamed, { name: each.name }), () => { groups = groups.filter((other) => other !== each); })));
  };
  const { field, box } = finder(managing, { groups: true, label: text.findBoth, except: () => [...people.map((each) => each.userId), ...groups.map((each) => each.id)],
    choose: ({ person, group }) => {
      if (person) people = [...people, person];
      if (group) groups = [...groups, group];
      field.value = "";
      field.dispatchEvent(new Event("input"));
      show();
      field.focus();
    } });
  some.append(chosen, box);
  const choices = element("div", undefined, "manage-choices");
  choices.setAttribute("role", "radiogroup");
  choices.setAttribute("aria-label", text.audience);
  let pointed = false;
  choices.addEventListener("keydown", () => { pointed = false; });
  for (const [value, label] of [["everyone", text.everyone], ["guests", text.everyoneAndGuests], ["some", text.some]] as const) {
    const line = element("label", undefined, "pick"), radio = element("input");
    radio.type = "radio";
    radio.name = "manage-audience";
    radio.value = value;
    radio.checked = of === value;
    radio.dataset.at = `audience ${value}`;
    line.addEventListener("pointerdown", () => { pointed = true; });
    radio.addEventListener("change", () => {
      of = value;
      problem.textContent = "";
      show();
      // A pointer's press goes on to who; the arrows that move among the choices stay on them.
      if (pointed && value === "some") field.focus();
    });
    line.append(radio, element("span", label));
    choices.append(line);
  }
  undo.addEventListener("click", () => {
    of = app.who.of;
    people = [...(app.who.people ?? [])];
    groups = [...app.groups];
    problem.textContent = "";
    for (const radio of choices.querySelectorAll("input")) radio.checked = radio.value === of;
    show();
    // This button goes with what it took back.
    choices.querySelector<HTMLInputElement>("input:checked")?.focus();
  });
  save.addEventListener("click", () => {
    if (of === "some" && !people.length && !groups.length) {
      problem.textContent = text.someNone;
      return;
    }
    managing.run([save, undo], problem, async () => {
      const given = { who: { ...app.who, of, ...(of === "some" ? { people } : {}) }, groups: of === "some" ? groups : app.groups };
      await managing.send("admin/audience", of === "some" ? { people: people.map((each) => each.userId), groups: groups.map((each) => each.id) } : { everyone: true, guests: of === "guests" });
      // Chosen on meanwhile: that is still to be saved, over what was now.
      Object.assign(app, given);
      show();
      await managing.again(`audience ${given.who.of}`);
    });
  });
  show();
  return part("audience", text.audience, choices, some, ...(app.managers.handed ? [element("p", text.audienceManagers, "muted")] : []), acts, problem);
}
