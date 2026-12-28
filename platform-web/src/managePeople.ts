// Who manages the app, in the window of its management (manage.ts): someone it
// was given to passes their own part to another person, or stops managing it.
// The last who can gives it back to the server's administrators, who then see
// its files. Who else manages it the administrators say.
import { finder } from "./manageAudience";
import { named, part, press, problemLine, type Managing, type Person } from "./manage";
import { element, ownWords } from "./parts";
import { withNames } from "./words";

export function managersSection(managing: Managing): HTMLElement {
  const { app, text } = managing;
  const people = app.managers.people ?? [];
  const disk = element("p", text.disk, "muted");
  if (!app.managers.handed) return part("managers", text.managers, element("p", text.administrators), element("p", text.handFrom, "muted"), disk);
  const names = ownWords(element("p", named(people.filter((person) => !person.off), managing.language))), off = people.filter((person) => person.off);
  const inside: HTMLElement[] = [names, ...(off.length ? [element("p", withNames(text.managersOff, { names: named(off, managing.language) }), "muted")] : []), disk];
  if (app.you) {
    const problem = problemLine();
    const pass = press(text.pass), leave = press(text.leave);
    const acts = element("div", undefined, "manage-acts");
    acts.append(pass, leave);
    const asking = element("div", undefined, "manage-asking");
    asking.hidden = true;
    let pressed = pass;
    const ask = (...inside: HTMLElement[]) => {
      problem.textContent = "";
      asking.replaceChildren(...inside);
      asking.hidden = false;
      asking.dataset.unsaved = "";
      acts.hidden = true;
    };
    const back = () => {
      asking.hidden = true;
      delete asking.dataset.unsaved;
      acts.hidden = false;
      pressed.focus();
    };
    // A question, its yes and its no.
    const sure = (said: string, yes: string, body: object) => {
      const go = press(yes, "first"), no = press(text.cancel);
      const both = element("div", undefined, "manage-acts");
      both.append(go, no);
      no.addEventListener("click", back);
      go.addEventListener("click", () => managing.run([go, no], problem, async () => {
        await managing.send("managed/pass", body);
        // Theirs no more: the window has nothing of it to show.
        managing.close();
      }));
      ask(element("p", said), both);
      no.focus();
    };
    pass.addEventListener("click", () => {
      pressed = pass;
      const no = press(text.cancel);
      no.addEventListener("click", back);
      const { field, box } = finder(managing, { groups: false, label: text.findPerson, except: () => people.map((person) => person.userId),
        choose: ({ person }: { person?: Person }) => { if (person) sure(withNames(text.passSure, { name: person.name || person.email }), text.passGo, { to: person.userId }); } });
      ask(element("p", text.passLead), box, no);
      field.focus();
    });
    leave.addEventListener("click", () => {
      pressed = leave;
      const last = people.filter((person) => !person.off).length < 2;
      sure(last ? text.returnSure : text.leaveSure, last ? text.returnGo : text.leaveGo, last ? { giveBack: true } : {});
    });
    inside.push(acts, asking, problem);
  }
  return part("managers", text.managers, ...inside);
}
