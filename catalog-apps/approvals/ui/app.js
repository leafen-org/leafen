// The Approvals app's screen: what waits for the person, what they asked
// for, and a new request. Every change goes through the app's actions,
// whose rules run on the server; the screen only shows and asks.
import { failureLine, failureNext } from "./app-failure.js";
import { connect } from "./leafen-app-sdk.js";
import { nameScreen } from "./screen-words.js";
import { applyTheme, element as h, wordsFor } from "./i18n.js";
import { currencyOf, money } from "./money.js";

const app = await connect();
const w = wordsFor(app.context);
applyTheme(app);
nameScreen(app.context, w.title);
const root = document.getElementById("app");
const tabs = ["waiting", "mine", "new"];
let tab = tabs.includes(placeOf(app.context.path)) ? placeOf(app.context.path) : "waiting";
// The lists come a window at a time (waitingNext, mineNext: the next one's cursor); the person's own are those
// not decided yet, the decided ones the requests database's (database: its page).
let data = { waiting: [], waitingNext: "", mine: [], mineNext: "", counts: {}, database: "" };
let people = new Map();
let members = [];
let more = false;
let me = "";
let draft = null;
// What the last press did or why it was refused, said on the screen it left the person on and gone once they move
// to another tab or draft; trouble is why the lists couldn't be read, until they are.
let message = "";
let trouble = "";

function placeOf(path) {
  return String(path || "").split(/[?#]/u)[0].replace(/^\/+/u, "");
}

// The draft a page's or a row's menu line just made, which its notice opens here ("new?draft=<id>").
function draftOf(path) {
  return new URLSearchParams(String(path || "").split("?")[1]?.split("#")[0] ?? "").get("draft") ?? "";
}

function openDraft(id) {
  const found = data.mine.find((item) => item.id === id && item.status === "초안") ?? (data.draft?.id === id ? data.draft : null);
  if (!found) return false;
  draft = found;
  tab = "new";
  return true;
}

function name(id) {
  return people.get(id) || id || "—";
}

// A request's amount, in the currency of the page it is about when the person reads that page (money.js).
function amount(item) {
  return money(item.amount, linkedPage(item) ? pageFacts.get(linkedPage(item))?.currency : "", app.context.locale);
}

function remember(list) {
  for (const person of list) people.set(person.id, person.name);
}

// The people who may use the app here, by name, the first window of them;
// the approver is one of them. When more follow (nextCursor) the form finds
// the approver by name or email instead of offering only those first ones.
async function loadPeople() {
  const listed = await app.api("GET", "/app-people");
  members = listed.body?.people ?? [];
  more = Boolean(listed.body?.nextCursor);
  me = listed.body?.you ?? "";
  remember(members);
}

// The names of those the lists show that the first window didn't hold, a
// hundred at a time; one who may no longer use the app stays an id.
async function loadNames() {
  const ids = [...new Set([...data.waiting.map((item) => item.requester), ...data.mine.map((item) => item.approver)])]
    .filter((id) => id && !people.has(id));
  for (let start = 0; start < ids.length; start += 100) {
    const asked = ids.slice(start, start + 100);
    const listed = await app.api("GET", `/app-people?ids=${asked.map(encodeURIComponent).join(",")}`);
    remember(listed.body?.people ?? []);
    for (const id of asked) if (!people.has(id)) people.set(id, "");
  }
}

// The draft a notice opens the form at, read with the lists wherever it is in them.
async function load(draftId = "") {
  const result = await app.action("overview", draftId ? { draft: draftId } : {});
  data = result.output;
}

// The next window of a list, on from the last one read.
async function readMore(which, button) {
  button.disabled = true;
  try {
    const { output } = await app.action("more", { which, cursor: data[`${which}Next`] });
    data = { ...data, [which]: [...data[which], ...output.requests], [`${which}Next`]: output.nextCursor };
    await loadNames();
  } catch (error) {
    message = failure(error);
  }
  render();
  showPageFacts();
}

// What the lists take from the pages requests are about, each read once as the person: its title, which names a
// draft a page's or a row's menu line started — it has no title of its own until it is sent, and three read
// "Untitled" side by side — and the currency its amount is in. Read after the lists show, what waits first, so
// opening the app doesn't wait on them; past the first hundred pages an amount is a number alone.
const pageFacts = new Map();
const PAGE_READS_MAX = 100;
async function loadPageFacts() {
  const ids = [...new Set([...data.waiting, ...data.mine].map(linkedPage))].filter((id) => id && !pageFacts.has(id))
    .slice(0, PAGE_READS_MAX);
  if (!ids.length) return false;
  await Promise.all(ids.map(async (id) => { pageFacts.set(id, await pageDetails(id)); }));
  return true;
}

// The lists again once their pages are read; a form being filled in is left as it is.
function showPageFacts() {
  void loadPageFacts().then((read) => { if (read && tab !== "new") render(); }, () => {});
}

function failure(error) {
  const text = String(error?.message || error || "");
  // The person chose not to allow it: nothing went wrong, so nothing is said.
  if (error?.code === "LEAFEN_APP_APPROVAL_DECLINED" || text.startsWith("LEAFEN_APP_APPROVAL_DECLINED")) return "";
  // The worker says why in English, for agents too; the screen says it in the person's words, its own reasons
  // or the shared ones (app-failure.js) — never the English.
  return failureLine(app.context, error, (reason) => w.reasons?.[reason]);
}

function counts() {
  const c = data.counts || {};
  return h("section", { class: "counts", "aria-label": w.title },
    h("div", { class: "count" }, h("b", {}, String(c["대기"] ?? 0)), h("span", {}, w.countWaiting)),
    h("div", { class: "count" }, h("b", {}, String(c["승인"] ?? 0)), h("span", {}, w.countApproved)),
    h("div", { class: "count" }, h("b", {}, String(c["반려"] ?? 0)), h("span", {}, w.countRejected)));
}

// The page a request links to, as the rules wrote it ("/p/<id>"); the rules
// alone say what a page's ID may be.
function linkedPage(item) {
  return /^\/p\/(.+)$/u.exec(String(item?.page || ""))?.[1] ?? "";
}

function pageLink(item) {
  const id = linkedPage(item);
  if (!id) return null;
  return h("a", { class: "link", href: "#", on: { click: (event) => { event.preventDefault(); void app.openPage(id); } } }, w.openPage);
}

function waitingItem(item) {
  const note = h("input", { class: "note", placeholder: w.note, "aria-label": w.note });
  const decide = async (key, button) => {
    button.disabled = true;
    try {
      await app.action(key, { requestId: item.id, ...(note.value.trim() ? { note: note.value.trim() } : {}) });
      message = key === "approve" ? w.approved : w.rejected;
      await refresh();
    } catch (error) {
      message = failure(error);
      render();
    }
  };
  const approve = h("button", { class: "primary", type: "button", "data-approve": item.id }, w.approve);
  const reject = h("button", { class: "secondary", type: "button", "data-reject": item.id }, w.reject);
  approve.addEventListener("click", () => void decide("approve", approve));
  reject.addEventListener("click", () => void decide("reject", reject));
  return h("article", { class: "item", "data-request": item.id },
    h("header", {}, h("h2", {}, item.title || w.untitled), h("span", { class: "chip", "data-status": item.status }, w.statuses[item.status] ?? item.status)),
    h("div", { class: "meta" }, `${w.from(name(item.requester))} · ${amount(item)}`),
    item.reason ? h("p", { class: "reason" }, item.reason) : null,
    h("div", { class: "actions" }, note, approve, reject, pageLink(item)));
}

// Deletes one of the person's own drafts: gone from the list at the press; if the rules refuse, back with the reason,
// and read again, as it may have been sent meanwhile (by their agent, say).
function discardDraft(item) {
  const before = data.mine;
  data.mine = data.mine.filter((each) => each.id !== item.id);
  message = w.discarded;
  if (tab === "new") go("mine");
  else render();
  void app.action("discard", { requestId: item.id }).catch((error) => {
    data.mine = before;
    message = failure(error);
    render();
    void refresh();
  });
}

// A draft's delete, last in its row of buttons, as a mail's draft keeps its own.
function discardButton(item) {
  return h("button", { class: "secondary discard", type: "button", "data-discard": item.id, on: { click: () => discardDraft(item) } }, w.discard);
}

function mineItem(item) {
  const drafted = item.status === "초안";
  const finish = drafted
    ? h("button", { class: "secondary", type: "button", "data-finish": item.id, on: { click: () => { draft = item; move("new"); } } }, w.finish)
    : null;
  return h("article", { class: "item", "data-request": item.id },
    h("header", {}, h("h2", {}, item.title || pageFacts.get(linkedPage(item))?.title || w.untitled), h("span", { class: "chip", "data-status": item.status }, w.statuses[item.status] ?? item.status)),
    h("div", { class: "meta" }, [item.approver ? w.to(name(item.approver)) : null, item.amount ? amount(item) : null, item.decided || null].filter(Boolean).join(" · ")),
    item.note ? h("p", { class: "reason" }, item.note) : null,
    h("div", { class: "actions" }, finish, pageLink(item), drafted ? discardButton(item) : null));
}

// The approver's choices: those a list holds but the person, the one chosen
// kept while a search shows others.
function fillApprover(approver, list, searched) {
  const chosen = approver.value;
  const shown = list.filter((person) => person.id !== me);
  if (chosen && !shown.some((person) => person.id === chosen)) shown.unshift({ id: chosen, name: name(chosen) });
  approver.replaceChildren(h("option", { value: "" }, searched && !shown.length ? w.noMatch : w.choose),
    ...shown.map((person) => h("option", { value: person.id }, person.name || person.id)));
  approver.value = chosen;
}

// Whom a request may go to, a window at a time: for one about a page, the people of that page's workspace, as a
// person picker there offers them (?page=) — the organization's everyone offered a client's own people as approvers
// of a quote in the studio's workspace, which they couldn't open; for any other, everyone who may use the app here.
function peopleAsked(pageId, text) {
  const query = new URLSearchParams();
  if (text) query.set("q", text);
  if (pageId) query.set("page", pageId);
  const asked = query.toString();
  return `/app-people${asked ? `?${asked}` : ""}`;
}

// With more people than a window, the approver is found by name or email;
// the latest search alone fills the choices.
function approverSearch(approver, pageId) {
  let timer = 0;
  let asked = 0;
  return h("input", { type: "search", name: "approverSearch", placeholder: w.findApprover, "aria-label": w.findApprover, autocomplete: "off",
    on: { input: (event) => {
      const text = event.target.value.trim();
      const turn = ++asked;
      clearTimeout(timer);
      timer = setTimeout(async () => {
        try {
          const listed = await app.api("GET", peopleAsked(pageId, text));
          if (turn !== asked) return;
          remember(listed.body?.people ?? []);
          fillApprover(approver, listed.body?.people ?? [], Boolean(text));
        } catch {
          // The choices stay as they were; the next letter asks again.
        }
      }, 200);
    } } });
}

// A draft started from a page's or a row's menu takes, while it has none of its own, that page's title, its
// amount — a number of its named as one, or its only one shown as money — and the one person a person property
// named as the approver holds, as the person reads the page; they change any of them before sending. A draft's
// title and amount were empty, the page's name and sum left to type again, and a row's approver chosen again.
const AMOUNT_NAMES = /금액|합계|총액|결제|amount|total|price|cost/iu;
const APPROVER_NAMES = /결재자|승인자|approver/iu;
const PLAIN_NUMBERS = new Set(["number", "number_with_commas", "comma", "percent"]);
async function pageDetails(pageId) {
  const row = await app.api("GET", `/database-rows/${encodeURIComponent(pageId)}/page?limit=1`).catch(() => null);
  if (row?.body?.row) {
    const values = row.body.row.values ?? {}, properties = row.body.properties ?? [];
    const valueOf = (property) => values[property.id]?.value;
    const title = properties.find((property) => property.type === "title");
    const numbers = properties.filter((property) => property.type === "number" && typeof valueOf(property) === "number");
    const money = numbers.filter((property) => !PLAIN_NUMBERS.has(String(property.config?.numberFormat ?? "number")));
    const chosen = numbers.find((property) => AMOUNT_NAMES.test(property.name)) ?? (money.length === 1 ? money[0] : undefined);
    const approvers = properties.filter((property) => property.type === "person" && APPROVER_NAMES.test(property.name))
      .map(valueOf).filter((people) => Array.isArray(people) && people.length === 1);
    // The amount property's currency, though its value be empty now; a plain number names none.
    const shownAs = chosen ?? properties.find((property) => property.type === "number" && AMOUNT_NAMES.test(property.name));
    return { title: typeof valueOf(title ?? {}) === "string" ? valueOf(title) : "", amount: chosen ? valueOf(chosen) : undefined,
      approver: approvers.length === 1 ? String(approvers[0][0]) : "", currency: currencyOf(shownAs?.config?.numberFormat) };
  }
  const page = await app.api("GET", `/pages/${encodeURIComponent(pageId)}`).catch(() => null);
  const named = page?.body?.page?.title ?? page?.body?.title;
  return { title: typeof named === "string" ? named : "" };
}

function fillFromPage(item, { title, total, totalName, approver }) {
  const pageId = linkedPage(item);
  if (!pageId) return;
  void pageDetails(pageId).then(async (found) => {
    if (draft !== item) return;
    // The amount is in the page's currency, which the request shows it in.
    if (found.currency) totalName.textContent = w.formAmountIn(found.currency);
    if (item.title) return;
    if (!title.value && found.title) title.value = found.title;
    if (!total.value && typeof found.amount === "number" && found.amount >= 0) total.value = String(found.amount);
    if (approver.value || !found.approver || found.approver === me) return;
    // Only one the request may go to is chosen; the list may not have reached them yet.
    const listed = await app.api("GET", `/app-people?ids=${encodeURIComponent(found.approver)}&page=${encodeURIComponent(pageId)}`).catch(() => null);
    const person = (listed?.body?.people ?? []).find((each) => each.id === found.approver);
    if (draft !== item || approver.value || !person) return;
    remember([person]);
    if (![...approver.options].some((option) => option.value === person.id)) approver.append(h("option", { value: person.id }, person.name || person.id));
    approver.value = person.id;
  });
}

function newForm() {
  const pageId = linkedPage(draft);
  const title = h("input", { name: "title", required: true, value: draft?.title ?? "" });
  const approver = h("select", { name: "approver", required: true, "aria-label": w.formApprover });
  const approverLabel = h("label", {}, w.formApprover, approver);
  const nobody = h("p", { class: "status", "data-nobody-else": true }, w.nobodyElse);
  let finder = null;
  const offer = (list, moreFollow) => {
    fillApprover(approver, list, false);
    const others = list.filter((person) => person.id !== me);
    // With one other person there is nothing to choose.
    if (!moreFollow && others.length === 1 && !approver.value) approver.value = others[0].id;
    if (moreFollow && !finder) approver.before(finder = approverSearch(approver, pageId));
    if (!moreFollow && finder) { finder.remove(); finder = null; }
    if (!moreFollow && !others.length) approverLabel.after(nobody);
    else nobody.remove();
  };
  if (pageId) {
    approver.replaceChildren(h("option", { value: "" }, w.loading));
    // A page no longer read leaves the request about no workspace: everyone who may use the app is offered.
    void app.api("GET", peopleAsked(pageId, "")).then((listed) => {
      if (draft?.page !== `/p/${pageId}`) return;
      remember(listed.body?.people ?? []);
      offer(listed.body?.people ?? [], Boolean(listed.body?.nextCursor));
    }).catch(() => offer(members, more));
  }
  const total = h("input", { name: "amount", type: "number", min: 0, step: "any", inputmode: "decimal", value: draft?.amount ? String(draft.amount) : "" });
  const totalName = h("span", {}, w.formAmount);
  const reason = h("textarea", { name: "reason" });
  const error = h("p", { class: "error", role: "alert" });
  const send = h("button", { class: "primary", type: "submit" }, w.send);
  const form = h("form", { "data-new-request": true },
    h("label", {}, w.formTitle, title), approverLabel, h("label", {}, totalName, total),
    h("label", {}, w.formReason, reason), draft?.page ? h("div", { class: "meta" }, `${w.formPage}: `, pageLink(draft)) : null, error,
    h("div", { class: "actions form-actions" }, send, draft?.status === "초안" ? discardButton(draft) : null));
  if (!pageId) offer(members, more);
  if (draft) fillFromPage(draft, { title, total, totalName, approver });
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    send.disabled = true;
    error.textContent = "";
    const pageId = linkedPage(draft);
    try {
      // A draft about a page is sent on by its page (the rules find the person's draft for it): named by its own id,
      // Leafen's confirmation showed it as "Untitled", as it has no title until it is sent.
      await app.action("submit", {
        title: title.value.trim(), approver: approver.value, amount: Number(total.value || 0), reason: reason.value.trim(),
        ...(pageId ? { pageId } : draft ? { requestId: draft.id } : {}),
      });
      draft = null;
      message = w.sent;
      await refresh();
      go("mine");
    } catch (failed) {
      error.textContent = failure(failed);
      send.disabled = false;
    }
  });
  return form;
}

function render() {
  const list = tab === "waiting" ? data.waiting : data.mine;
  root.replaceChildren(...[
    h("h1", {}, w.title), h("p", { class: "lead" }, w.lead), counts(),
    h("nav", { "aria-label": w.title }, tabs.map((key) => h("button", {
      type: "button", "aria-current": key === tab ? "page" : false, "data-tab": key, on: { click: () => move(key) },
    }, w[key]))),
    ...[trouble, message].filter(Boolean).map((text) => h("p", { class: "status", role: "status" }, text)),
    tab === "new" ? newForm()
      : list.length ? h("section", {}, list.map(tab === "waiting" ? waitingItem : mineItem))
        : h("p", { class: "empty" }, tab === "waiting" ? w.emptyWaiting : w.emptyMine),
    tab !== "new" && data[`${tab}Next`]
      ? h("button", { class: "secondary more", type: "button", "data-more": tab, on: { click: (event) => void readMore(tab, event.currentTarget) } }, w.showMore) : null,
    tab === "mine" && data.database
      ? h("a", { class: "link", href: "#", "data-decided": true, on: { click: (event) => { event.preventDefault(); void app.openPage(data.database); } } }, w.seeDecided) : null,
  ].filter(Boolean));
}

function go(next) {
  if (next !== "new") draft = null;
  tab = next;
  void app.navigate(next);
  render();
}

// The person's own move to another tab or draft: what was said on the last one doesn't follow.
function move(next) {
  message = "";
  go(next);
}

async function refresh(draftId = "") {
  try {
    await load(draftId);
    await loadNames();
    trouble = "";
  } catch (error) {
    trouble = `${w.failed} ${failure(error)} ${failureNext(app.context)}`;
  }
  render();
  showPageFacts();
}

app.onLocation((path) => {
  const next = placeOf(path);
  if (next === "new" && draftOf(path)) {
    message = "";
    // A draft made since the list was read is read again.
    const id = draftOf(path);
    void (openDraft(id) ? Promise.resolve() : refresh(id).then(() => openDraft(id))).then(render);
    return;
  }
  if (tabs.includes(next)) {
    if (next !== tab) message = "";
    tab = next;
    render();
  }
});
try {
  await Promise.all([loadPeople(), load(placeOf(app.context.path) === "new" ? draftOf(app.context.path) : "")]);
  await loadNames();
} catch (error) {
  trouble = `${w.failed} ${failure(error)} ${failureNext(app.context)}`;
}
if (placeOf(app.context.path) === "new" && draftOf(app.context.path)) openDraft(draftOf(app.context.path));
render();
showPageFacts();
