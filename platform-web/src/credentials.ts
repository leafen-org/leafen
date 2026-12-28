// A credential an app asks its person for — a mail account's user name and
// password — is typed here, in a window the platform draws on its own page
// over the app's screen, never in the app's frame: the server seals it and
// fills it only where the app connects with it (docs/platform-apps.md
// "Credentials"). The app hears whether it was given, never what.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { saidYes } from "./appPress";
import { openWindow, windowBusy } from "./appWindow";
import { element, ownWords, unsaid } from "./parts";
import { refusal } from "./refusals";
import { withApp, withNames, wordsIn } from "./words";

type Field = { key: string; name: string; secret?: boolean };
type Credential = { key: string; name: string; help?: string; fields: Field[]; given: boolean; account?: string };

/** What the server refused, and of what was typed which field and why, in a word (internal/outbound/credential_values.go). */
type Refusal = { error?: string; field?: string; why?: string };

/** Why a field doesn't hold what was typed, by its name; what stands for any other. */
function whyNot(text: ReturnType<typeof wordsIn<"credential">>, { why }: Refusal, name: string | undefined): string {
  const said = name === undefined ? undefined : why === "empty" ? text.empty : why === "short" ? text.short : why === "long" ? text.long : why === "lines" ? text.lines : undefined;
  return said ? withNames(said, { name: name ?? "" }) : text.invalid;
}

/** Asks the person for one of the app's credentials; answers whether they gave it. */
export async function askCredential(app: { slug: string; name: string }, key: string, session: Session, language: string): Promise<boolean> {
  const text = wordsIn(language, "credential");
  let list: { credentials: Credential[]; enabled: boolean };
  try {
    const response = await fetchSignedIn(`/a/${app.slug}/_/credentials`, {}, session);
    if (!response.ok) return false;
    list = (await response.json()) as typeof list;
  } catch {
    return false;
  }
  // One of several the app names (KEY:NAME), not given yet, is asked for as its KEY is.
  const asked = list.credentials.find((each) => each.key === key.split(":", 1)[0]);
  const credential = list.credentials.find((each) => each.key === key) ?? (asked && { ...asked, given: false, account: undefined });
  if (!credential) return false;
  let given = credential.given;
  if (await windowBusy()) return given;
  const title = withNames(text.title, { app: app.name, name: credential.name });
  const said = element("p", "", "problem");
  said.setAttribute("role", "alert");
  const form = element("form", undefined, "fields");
  const inputs = credential.fields.map((field) => {
    const label = element("label");
    const input = element("input");
    input.type = field.secret ? "password" : "text";
    input.name = field.key;
    input.autocomplete = "off";
    input.spellcheck = false;
    input.required = true;
    input.disabled = !list.enabled;
    // Whose it is now, where the person has more than one to tell apart.
    if (credential.account && field === credential.fields.find((each) => !each.secret)) input.placeholder = credential.account;
    label.append(ownWords(element("span", field.name)), input);
    return { field, input, label };
  });
  const save = element("button", text.save, "first");
  const cancel = element("button", text.cancel);
  save.type = "submit";
  cancel.type = "button";
  save.disabled = !list.enabled;
  const acts = element("div", undefined, "acts");
  acts.append(save, cancel);
  if (!list.enabled) said.textContent = text.off;
  form.append(...inputs.map((each) => each.label), said, acts);
  await openWindow({ asked: true, language, label: title, name: { credential: key }, first: () => (list.enabled ? inputs[0]?.input : cancel), draw: (over) => {
    if (given) {
      const remove = element("button", text.remove);
      remove.type = "button";
      remove.addEventListener("click", async () => {
        remove.disabled = true;
        const response = await fetchSignedIn(`/a/${app.slug}/_/credentials/${encodeURIComponent(key)}`, { method: "DELETE" }, session).catch(() => null);
        if (response?.ok) {
          given = false;
          over.close();
        } else {
          said.textContent = text.failed;
          remove.disabled = false;
        }
      });
      acts.append(remove);
    }
    over.card.append(element("h2", title), ...(credential.help ? [ownWords(element("p", credential.help))] : []), element("p", withApp(text.lead, app.name), "muted"), form);
    form.addEventListener("input", () => { said.textContent = ""; });
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      save.disabled = true;
      said.textContent = "";
      try {
        const response = await fetchSignedIn(`/a/${app.slug}/_/credentials/${encodeURIComponent(key)}`, {
          method: "PUT", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ values: Object.fromEntries(inputs.map(({ field, input }) => [field.key, input.value])) }),
        }, session);
        if (!response.ok) {
          const body = (await response.json().catch(() => ({}))) as Refusal;
          const at = inputs.find(({ field }) => field.key === body.field);
          said.textContent = body.error === "credentials_off" ? text.off
            : body.error === "too_many_accounts" ? refusal(language, body.error).message
            : body.error === "credential_invalid" ? whyNot(text, body, at?.field.name)
            : unsaid(body.error ?? "", text.failed);
          save.disabled = false;
          at?.input.focus();
          return;
        }
        given = true;
        saidYes();
        over.close(true);
      } catch {
        said.textContent = text.unreachable;
        save.disabled = false;
      }
    });
    cancel.addEventListener("click", () => over.close());
  } });
  // What was typed leaves the page with the window.
  for (const { input } of inputs) input.value = "";
  return given;
}
