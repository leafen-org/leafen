// An address in a list the server's administrator keeps for an app
// (docs/platform-apps.md "A list of addresses") is written here as in Server
// admin › Apps: in a window the platform draws on its own page over the app's
// screen, never in the app's frame. The app names the list, and may say what
// an address is called and where it is, as whoever sees to it wrote in the app:
// the fields then open with that, said to be the app's own words, with the host
// it goes to under them (goesTo.ts), to be read and changed before it is added.
// Nothing is let by that, what the app may do
// there is not the app's to choose, and it hears the number of the address
// written, no more; anyone but an administrator is told who writes one.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { saidYes } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { explainHere } from "./explain";
import { goesTo, hostOf } from "./goesTo";
import { element, ownWords, refusalOf, unsaid } from "./parts";
import { withNames, wordsIn } from "./words";

type May = "read" | "send" | "port";
type Asked = { shut?: boolean; writes: boolean; name: string; help?: string; allow?: May[]; full?: boolean };

/** The refusals this window has words for, by the platform's codes (internal/platform/addresses_admin.go). */
const said = ["address_invalid", "address_name", "address_allow", "address_port_only", "address_self", "address_leafen", "address_metadata",
  "address_nowhere", "address_unfound", "address_closed", "address_too_many"] as const;

/** What the app says of an address to add, for the fields to open with. */
export type Known = { name?: unknown; address?: unknown };

/** The longest name and address one of the list takes (internal/platform listNameRunes, internal/outbound WebAddress). */
const nameMost = 60, addressMost = 2000;

// Nothing the app wrote stands where it can't be seen, or turns how the rest reads; the joiners some scripts write with do.
const unseen = /(?![\u200c\u200d])[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]+/gu;
const nameOf = (said: unknown) => (typeof said === "string" ? Array.from(said.slice(0, 1000).replace(unseen, " ").trim()).slice(0, nameMost).join("").trim() : "");
const addressOf = (said: unknown) => (typeof said === "string" && said.length <= addressMost && !/[\s\p{Cc}\p{Cf}]/u.test(said.trim()) ? said.trim() : "");

type App = { slug: string; name: string };

async function listNow(app: App, list: string, session: Session): Promise<Asked | null> {
  const response = await fetchSignedIn(`/a/${app.slug}/_/addresses?setting=${encodeURIComponent(list)}`, {}, session).catch(() => null);
  return response?.ok ? ((await response.json()) as Asked) : null;
}

/**
 * Has an administrator write an address into one of the app's lists; answers its number, null where none was written.
 * A list that is off is turned on first, in the window that says why, and by whoever may: an address there would go nowhere.
 */
export async function askAddress(app: App, list: string, known: Known, session: Session, language: string): Promise<number | null> {
  const text = wordsIn(language, "address");
  let asked = await listNow(app, list, session);
  if (!asked || (await windowBusy())) return null;
  if (asked.shut) {
    // Its first address is asked for next, and not by that window.
    await explainHere(app, "network.relay", session, language, () => undefined, {}, false, (why) => why !== "not_approved");
    asked = await listNow(app, list, session);
    if (!asked || asked.shut) return null;
  }
  const { writes, full, allow: may = [], name: called, help } = asked;
  let number: number | null = null;
  const title = withNames(text.title, { app: app.name });
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const acts = element("div", undefined, "acts");
  const leave = element("button", writes && !full ? text.cancel : text.close);
  leave.type = "button";
  if (!writes || full) {
    acts.append(leave);
    await openWindow({ asked: true, language, label: title, name: { address: list }, first: () => leave, draw: (over) => {
      leave.addEventListener("click", () => over.close());
      over.card.append(element("h2", title), element("p", writes ? text.address_too_many : text.notYours), acts);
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
  name.maxLength = nameMost;
  name.dir = "auto";
  address.spellcheck = false;
  address.dir = "ltr";
  address.placeholder = "https://nas.example.com/";
  name.value = nameOf(known.name);
  address.value = addressOf(known.address);
  // A key held down for the app adds nothing it wrote: the way out has the focus then.
  const filled = name.value !== "" || address.value !== "";
  const goes = goesTo(text.goes);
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
  form.append(goes.line, element("p", text.hint, "muted"), choices, problem, acts);
  const draw = () => {
    goes.to(hostOf(address.value, { port: true }));
    for (const { each, box } of boxes) box.disabled = each !== "port" && portAlone();
  };
  draw();
  await openWindow({ asked: true, language, label: title, name: { address: list }, first: () => (filled ? leave : name), draw: (over) => {
    leave.addEventListener("click", () => over.close());
    over.card.append(element("h2", title), ...(help ? [ownWords(element("p", help))] : []), element("p", withNames(text.lead, { name: called }), "muted"),
      ...(filled ? [element("p", withNames(text.filled, { app: app.name }))] : []), form);
    form.addEventListener("input", () => {
      problem.textContent = "";
      draw();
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
