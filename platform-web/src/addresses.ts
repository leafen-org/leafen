// An address in a list the server's administrator keeps for an app
// (docs/platform-apps.md "A list of addresses") is written here as in Server
// admin › Apps: in a window the platform draws on its own page over the app's
// screen, never in the app's frame. The app opens it empty and by the list's
// key alone — nothing it says of an address is in it —, and hears the number
// of the address written, no more; anyone but an administrator is told who
// writes one.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { saidYes } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { element, ownWords, refusalOf, unsaid } from "./parts";
import { withNames, wordsIn } from "./words";

type May = "read" | "send" | "port";
type Asked = { writes: boolean; name: string; help?: string; allow?: May[]; full?: boolean };

/** The refusals this window has words for, by the platform's codes (internal/platform/addresses_admin.go). */
const said = ["address_invalid", "address_name", "address_allow", "address_port_only", "address_self", "address_leafen", "address_metadata",
  "address_nowhere", "address_unfound", "address_closed", "address_too_many"] as const;

/** Has an administrator write an address into one of the app's lists; answers its number, null where none was written. */
export async function askAddress(app: { slug: string; name: string }, list: string, session: Session, language: string): Promise<number | null> {
  const text = wordsIn(language, "address");
  const response = await fetchSignedIn(`/a/${app.slug}/_/addresses?setting=${encodeURIComponent(list)}`, {}, session).catch(() => null);
  if (!response?.ok) return null;
  const asked = (await response.json()) as Asked, may = asked.allow ?? [];
  if (await windowBusy()) return null;
  let number: number | null = null;
  const title = withNames(text.title, { app: app.name });
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const acts = element("div", undefined, "acts");
  const leave = element("button", asked.writes && !asked.full ? text.cancel : text.close);
  leave.type = "button";
  if (!asked.writes || asked.full) {
    acts.append(leave);
    await openWindow({ asked: true, language, label: title, name: { address: list }, first: () => leave, draw: (over) => {
      leave.addEventListener("click", () => over.close());
      over.card.append(element("h2", title), element("p", asked.writes ? text.address_too_many : text.notYours), acts);
    } });
    return null;
  }
  const form = element("form", undefined, "fields");
  const typed = (label: string, name: string) => {
    const line = element("label"), input = element("input");
    input.type = "text";
    input.name = name;
    input.autocomplete = "off";
    input.required = true;
    line.append(element("span", label), input);
    form.append(line);
    return input;
  };
  const name = typed(text.name, "name"), address = typed(text.address, "address");
  name.maxLength = 60;
  address.spellcheck = false;
  address.dir = "ltr";
  address.placeholder = "https://nas.example.com/";
  const choices = element("fieldset", undefined, "checks");
  choices.append(element("legend", text.label));
  const boxes = may.map((each) => {
    const line = element("label", undefined, "check"), box = element("input");
    box.type = "checkbox";
    // Sending is let by a press of theirs alone, but where it is all the app asks.
    box.checked = may.length === 1 || each !== "send";
    line.append(box, element("span", text[each]));
    choices.append(line);
    return { each, box };
  });
  // A host and a port alone has its port checked, and nothing else.
  const portAlone = () => address.value.trim() !== "" && !address.value.includes("://") && /:\d+\s*$/u.test(address.value);
  const allowed = () => boxes.filter(({ each, box }) => (portAlone() ? each === "port" : box.checked)).map(({ each }) => each);
  const save = element("button", text.save, "first");
  save.type = "submit";
  acts.append(save, leave);
  form.append(element("p", text.hint, "muted"), choices, problem, acts);
  await openWindow({ asked: true, language, label: title, name: { address: list }, first: () => name, draw: (over) => {
    leave.addEventListener("click", () => over.close());
    over.card.append(element("h2", title), ...(asked.help ? [ownWords(element("p", asked.help))] : []), element("p", withNames(text.lead, { name: asked.name }), "muted"), form);
    form.addEventListener("input", () => {
      problem.textContent = "";
      for (const { each, box } of boxes) box.disabled = each !== "port" && portAlone();
    });
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      save.disabled = leave.disabled = true;
      problem.textContent = "";
      try {
        const answered = await fetchSignedIn("/a/_platform/api/admin/address", { method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ app: `app:${app.slug}`, setting: list, name: name.value.trim(), address: address.value.trim(), allow: allowed() }) }, session);
        if (answered.ok) {
          number = ((await answered.json()) as { number: number }).number;
          saidYes();
          over.close(true);
          return;
        }
        const { code } = await refusalOf(answered), known = said.find((each) => each === code);
        problem.textContent = known ? text[known] : unsaid(code, text.failed);
        (known === "address_name" ? name : address).focus();
      } catch {
        problem.textContent = text.unreachable;
      }
      save.disabled = leave.disabled = false;
    });
  } });
  return number;
}
