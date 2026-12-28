// A webhook of another service that a person gives an app to send to
// (docs/platform-apps.md "Webhooks people give the app"): typed here, in
// a window the platform draws on its own page over the app's screen, never in
// the app's frame. An address like this lets whoever has it write there, so
// the app hears its id, its name and its host, and no one reads it again, the
// one who typed it either. The app opens the window by the list's key alone and
// fills nothing in: where it goes is what the person reads under what they typed.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { saidYes } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { element, ownWords, refusalOf, unsaid } from "./parts";
import { withNames, wordsIn } from "./words";

export type HookGiven = { id: string; name: string; host: string };
type Asked = { gives: boolean; why?: string; name: string; help?: string; full?: boolean; hook?: HookGiven & { mine: boolean } };

/** The refusals this window has words for, by the platform's codes (internal/platform/hook_give.go). */
const said = ["hook_address_invalid", "hook_address_http", "hook_address_name", "hook_address_leafen", "hook_address_closed", "hook_address_unfound", "hook_address_refused",
  "hook_address_often", "hook_address_rules", "hook_address_full", "hook_address_off", "hook_address_administrators", "hook_address_not_found"] as const;

const saysNo = (text: ReturnType<typeof wordsIn<"hook">>, code: string) => {
  const known = said.find((each) => each === code);
  return known ? text[known] : unsaid(code, text.failed);
};

/** The host an address goes to, as the server looks it up; "" while it is none. */
function hostOf(typed: string): string {
  const address = typed.trim();
  return /^https?:\/\/[^/]/iu.test(address) && URL.canParse(address) ? new URL(address).hostname : "";
}

/** Has the person give one of the app's lists a webhook, or change one of theirs there; answers what the app is told of it, null where none was given. */
export async function askHook(app: { slug: string; name: string }, list: string, change: string | undefined, session: Session, language: string): Promise<HookGiven | null> {
  const text = wordsIn(language, "hook"), at = `/a/${app.slug}/_/hook-addresses`;
  const response = await fetchSignedIn(`${at}?key=${encodeURIComponent(list)}${change === undefined ? "" : `&hook=${encodeURIComponent(change)}`}`, {}, session).catch(() => null);
  if (!response?.ok) return null;
  const asked = (await response.json()) as Asked;
  if (await windowBusy()) return null;
  const title = withNames(change === undefined ? text.title : text.titleChange, { app: app.name });
  const acts = element("div", undefined, "acts");
  const refused = !asked.gives ? saysNo(text, asked.why ?? "") : asked.full ? text.hook_address_full
    : change === undefined ? "" : !asked.hook ? text.hook_address_not_found : !asked.hook.mine ? text.notYours : "";
  const leave = element("button", refused ? text.close : text.cancel);
  leave.type = "button";
  if (refused) {
    acts.append(leave);
    await openWindow({ asked: true, language, label: title, name: { hook: list }, first: () => leave, draw: (over) => {
      leave.addEventListener("click", () => over.close());
      over.card.append(element("h2", title), element("p", refused), acts);
    } });
    return null;
  }
  let given: HookGiven | null = null;
  const form = element("form", undefined, "fields");
  const typed = (label: string, name: string) => {
    const line = element("label"), input = element("input");
    input.type = "text";
    input.name = name;
    input.autocomplete = "off";
    line.append(element("span", label), input);
    form.append(line);
    return input;
  };
  const name = typed(text.name, "name"), address = typed(text.address, "address");
  name.maxLength = 60;
  name.required = true;
  name.value = asked.hook?.name ?? "";
  address.required = !asked.hook;
  address.spellcheck = false;
  address.dir = "ltr";
  address.placeholder = asked.hook ? text.kept : "https://";
  // Where it goes stands out, so an address that only looks like the one they meant is seen for what it is.
  const goes = element("p", undefined, "goes"), host = element("bdi", asked.hook?.host ?? "");
  goes.setAttribute("role", "status");
  goes.append(element("span", text.goes, "muted"), host);
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  const save = element("button", asked.hook ? text.change : text.save, "first");
  save.type = "submit";
  acts.append(save, leave);
  form.append(goes, element("p", text.hint, "muted"), problem, acts);
  const draw = () => {
    host.textContent = address.value.trim() ? hostOf(address.value) : (asked.hook?.host ?? "");
    goes.hidden = !host.textContent;
  };
  draw();
  await openWindow({ asked: true, language, label: title, name: { hook: list }, first: () => name, draw: (over) => {
    leave.addEventListener("click", () => over.close());
    over.card.append(element("h2", title), ...(asked.help ? [ownWords(element("p", asked.help))] : []), element("p", withNames(text.lead, { name: asked.name }), "muted"), form);
    form.addEventListener("input", () => {
      problem.textContent = "";
      draw();
    });
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      save.disabled = leave.disabled = true;
      problem.textContent = "";
      try {
        const answered = await fetchSignedIn(at, { method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ key: list, ...(asked.hook ? { hook: asked.hook.id } : {}), name: name.value.trim(), address: address.value.trim() }) }, session);
        if (answered.ok) {
          given = ((await answered.json()) as { hook: HookGiven }).hook;
          saidYes();
          over.close(true);
          return;
        }
        const { code } = await refusalOf(answered);
        problem.textContent = saysNo(text, code);
        (code === "hook_address_name" ? name : address).focus();
      } catch {
        problem.textContent = text.unreachable;
      }
      save.disabled = leave.disabled = false;
    });
  } });
  // What was typed leaves the page with the window.
  address.value = "";
  return given;
}

type Hook = { id: string; list?: string; name: string; host: string; by?: string; mine?: boolean; added: string; greeted?: string; used?: string;
  stopped?: "refused" | "left" | "unread" | "resting"; until?: string };

/** The webhooks an app sends to, for the window of what it does: whose each is, where it goes, and a way to take back one's own. */
export async function hooksSection(slug: string, session: Session, language: string): Promise<HTMLElement[]> {
  const text = wordsIn(language, "hook"), at = `/a/${slug}/_/hook-addresses`;
  const title = element("strong", text.section);
  const response = await fetchSignedIn(at, {}, session).catch(() => null);
  if (!response?.ok) return [title, element("p", text.unreadList)];
  const { hooks } = (await response.json()) as { hooks: Hook[] };
  if (!hooks.length) return [title, element("p", text.none, "muted")];
  const when = new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }), date = (at: string) => when.format(new Date(at));
  const list = element("ul", undefined, "hooks");
  const problem = element("p", "", "problem");
  problem.setAttribute("role", "alert");
  list.append(...hooks.map((hook) => {
    const line = element("li"), words = element("div"), name = element("p");
    line.dataset.hook = hook.id;
    name.append(element("bdi", hook.name), " ", element("bdi", hook.host, "muted"));
    const why = hook.stopped && {
      refused: text.stoppedRefused, left: text.stoppedLeft, unread: text.stoppedUnread,
      resting: withNames(text.stoppedResting, { date: hook.until ? date(hook.until) : "" }),
    }[hook.stopped];
    const added = hook.mine ? text.addedYours : hook.by ? text.addedBy : text.added;
    const said = [withNames(added, { name: hook.by ?? "", date: date(hook.added) })];
    if (hook.greeted) said.push(withNames(text.greeted, { date: date(hook.greeted) }));
    if (hook.used) said.push(withNames(text.used, { date: date(hook.used) }));
    words.append(name, element("p", said.join(" "), "muted"));
    if (why) words.append(element("p", why, "problem"));
    line.append(words);
    if (hook.mine) {
      const remove = element("button", text.remove);
      remove.type = "button";
      remove.setAttribute("aria-label", withNames(text.removeNamed, { name: hook.name }));
      remove.addEventListener("click", async () => {
        remove.disabled = true;
        problem.textContent = "";
        const gone = await fetchSignedIn(`${at}/${encodeURIComponent(hook.id)}`, { method: "DELETE" }, session).catch(() => null);
        if (gone?.ok || gone?.status === 404) {
          line.remove();
          if (!list.childElementCount) list.replaceWith(element("p", text.none, "muted"));
          return;
        }
        problem.textContent = gone ? text.removeFailed : text.unreachable;
        remove.disabled = false;
      });
      line.append(remove);
    }
    return line;
  }));
  return [title, list, problem];
}
