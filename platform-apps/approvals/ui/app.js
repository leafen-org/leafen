// The Approvals app's page: what waits for the person, what they asked for,
// every request they see, and a new one. Every change goes through the
// app's actions, whose rules run on the server; the page only shows and asks.
import { openPage, run, save } from "./leafen.js";
import { formatDay } from "./dates.js";
import { h, here, money, reason, w } from "./parts.js";

const reader = { locale: here.language, dateFormat: here.dateFormat, dateWords: w.days };
const root = document.getElementById("app");
const tabs = ["waiting", "mine", "all", "new"];
let tab = "waiting";
// The person's lists come a window at a time (waitingMore, mineMore: more follow).
let data = { waiting: [], waitingMore: false, mine: [], mineMore: false, counts: {}, places: [], me: "", allowed: true };
// A draft or a withdrawn request being finished in the form.
let draft = null;
// What the last press did or why it was refused, gone once the person moves on; trouble is why the lists couldn't be read.
let message = "";
let trouble = "";
// Every request: what finds them, the windows read and whether more follow.
let found = { workspace: "", status: "", text: "" };
let every = { requests: [], more: false, read: false };
// The titles of the pages drafts are about, which name a draft without a title of its own.
const pages = new Map();

const day = (moment) => (moment ? formatDay(new Date(moment), reader) : "");
const clock = (moment) => new Intl.DateTimeFormat(here.language, { hour: "numeric", minute: "2-digit" }).format(new Date(moment));
const statusChip = (item) => h("span", { class: "chip", "data-status": item.status }, w.statuses[item.status]);

function counts() {
  const count = (status, label) => h("div", { class: "count" }, h("b", {}, String(data.counts[status] ?? 0)), h("span", {}, label));
  return h("section", { class: "counts", "aria-label": w.title }, count("waiting", w.countWaiting), count("approved", w.countApproved),
    count("rejected", w.countRejected));
}

function pageLink(item) {
  if (!item.page) return null;
  return h("a", { class: "link", href: "#", on: { click: (event) => { event.preventDefault(); openPage(item.page); } } }, w.openPage);
}

// What was done to a request, read as it is opened.
function history(item) {
  const lines = h("ol");
  const said = { sent: "eventSent", approved: "eventApproved", rejected: "eventRejected", withdrawn: "eventWithdrawn" };
  const opened = async (event) => {
    if (!event.target.open || lines.childElementCount) return;
    try {
      const { events } = await run("history", { requestId: item.id });
      lines.replaceChildren(...events.map((each) => h("li", {}, h("time", { datetime: each.at }, `${day(each.at)} ${clock(each.at)}`), " ",
        w.say(said[each.what], { name: each.byName, to: each.approverName }),
        each.what === "sent" && each.amount ? ` · ${money(each.amount, each.currency)}` : "", each.note ? ` · ${each.note}` : "")));
    } catch (error) {
      lines.replaceChildren(h("li", {}, reason(error)));
    }
  };
  return h("details", { class: "history", on: { toggle: opened } }, h("summary", {}, w.history), lines);
}

// Runs a change of the person's, says what came of it and reads the lists again.
async function change(action, input, done, button) {
  button.disabled = true;
  try {
    await run(action, input);
    message = done;
  } catch (error) {
    message = reason(error);
  }
  await refresh();
}

function waitingItem(item) {
  const note = h("input", { class: "note", placeholder: w.note, "aria-label": w.note });
  const decide = (action, done) => (event) => void change(action, { requestId: item.id, note: note.value.trim() }, done, event.currentTarget);
  return h("article", { class: "item", "data-request": item.id },
    h("header", {}, h("h2", {}, item.title), statusChip(item)),
    h("div", { class: "meta" }, [w.say("from", { name: item.requesterName }), money(item.amount, item.currency), day(item.sentAt)].join(" · ")),
    item.reason ? h("p", { class: "reason" }, item.reason) : null,
    h("div", { class: "actions" }, note,
      h("button", { class: "primary", type: "button", "data-approve": item.id, on: { click: decide("approve", w.approved) } }, w.approve),
      h("button", { class: "secondary", type: "button", "data-reject": item.id, on: { click: decide("reject", w.rejected) } }, w.reject), pageLink(item)),
    item.round > 1 ? history(item) : null);
}

// A draft's delete, last in its row of buttons: gone from the list at the press, back with the reason if the rules refuse.
function discardButton(item) {
  const discard = () => {
    const before = data.mine;
    data.mine = data.mine.filter((each) => each.id !== item.id);
    message = w.discarded;
    go("mine");
    void run("discard", { requestId: item.id }).catch((error) => {
      data.mine = before;
      message = reason(error);
      void refresh();
    });
  };
  return h("button", { class: "secondary discard", type: "button", "data-discard": item.id, on: { click: discard } }, w.discard);
}

function mineItem(item) {
  const finish = (label) => h("button", { class: "secondary", type: "button", "data-finish": item.id, on: { click: () => { draft = item; tab = "new"; message = ""; render(); } } }, label);
  const withdraw = (event) => void change("withdraw", { requestId: item.id }, w.withdrew, event.currentTarget);
  const drafted = item.status === "draft";
  return h("article", { class: "item", "data-request": item.id },
    h("header", {}, h("h2", {}, item.title || pages.get(item.page) || w.untitled), statusChip(item)),
    h("div", { class: "meta" }, [item.approverName ? w.say("to", { name: item.approverName }) : "", item.amount ? money(item.amount, item.currency) : "",
      day(item.actedAt || item.createdAt)].filter(Boolean).join(" · ")),
    item.stuck ? h("p", { class: "stuck" }, w.stuck) : null,
    item.note ? h("p", { class: "reason" }, item.note) : null,
    h("div", { class: "actions" }, drafted ? finish(w.finish) : null, item.status === "withdrawn" ? finish(w.sendAgain) : null,
      item.status === "waiting" ? h("button", { class: "secondary", type: "button", "data-withdraw": item.id, on: { click: withdraw } }, w.withdraw) : null,
      pageLink(item), drafted ? discardButton(item) : null),
    drafted ? null : history(item));
}

function everyItem(item) {
  return h("article", { class: "item", "data-request": item.id },
    h("header", {}, h("h2", {}, item.title), statusChip(item)),
    h("div", { class: "meta" }, [w.say("fromTo", { name: item.requesterName, to: item.approverName }), item.amount ? money(item.amount, item.currency) : "",
      day(item.sentAt), data.places.length > 1 ? item.workspaceName : ""].filter(Boolean).join(" · ")),
    item.reason ? h("p", { class: "reason" }, item.reason) : null, history(item));
}

// The windows of every request, from the first or on from the last one read.
let reading = 0;
async function readEvery(on) {
  const turn = ++reading;
  const last = on ? every.requests.at(-1) : null;
  const next = await run("list", { ...found, ...(last ? { past: { sentAt: last.sentAt, id: last.id } } : {}) });
  if (turn !== reading) return;
  every = { requests: [...(on ? every.requests : []), ...next.requests], more: next.more, read: true };
  drawEvery();
}

let drawEvery = () => {};
function everyPart() {
  const list = h("section", {});
  const failed = (error) => list.replaceChildren(h("p", { class: "status", role: "status" }, reason(error)));
  drawEvery = () => list.replaceChildren(...(every.requests.length ? every.requests.map(everyItem) : every.read ? [h("p", { class: "empty" }, w.emptyAll)] : []),
    ...(every.more ? [h("button", { class: "secondary more", type: "button", on: { click: () => void readEvery(true).catch(failed) } }, w.showMore)] : []));
  let timer = 0;
  const look = (key, wait) => (event) => {
    found = { ...found, [key]: event.target.value.trim() };
    clearTimeout(timer);
    timer = setTimeout(() => void readEvery(false).catch(failed), wait);
  };
  const choice = (key, label, options) => h("select", { name: key, "aria-label": label, on: { change: look(key, 0) } }, h("option", { value: "" }, label),
    options.map(([value, name]) => h("option", { value, selected: found[key] === value }, name)));
  const keep = h("button", { class: "secondary", type: "button", "data-export": true, on: { click: () => void keepFile(keep) } }, w.exportCsv);
  drawEvery();
  void readEvery(false).catch(failed);
  return [h("div", { class: "filters" },
    h("input", { type: "search", name: "text", placeholder: w.search, "aria-label": w.search, value: found.text, on: { input: look("text", 200) } }),
    choice("status", w.anyStatus, ["waiting", "approved", "rejected", "withdrawn"].map((status) => [status, w.statuses[status]])),
    data.places.length > 1 ? choice("workspace", w.anyWorkspace, data.places.map((place) => [place.id, place.name])) : null, keep), list];
}

// The file of every request the filters find, as a table a spreadsheet opens.
// A press lets the page hand over a file for a few seconds: what took longer
// to read is handed over at the next one.
let written = null;
async function keepFile(button) {
  const asked = JSON.stringify(found);
  if (written?.asked !== asked) {
    button.disabled = true;
    button.textContent = w.exporting;
    try {
      const rows = [];
      for (let past = null, more = true; more;) {
        const next = await run("list", { ...found, limit: 200, ...(past ? { past } : {}) });
        rows.push(...next.requests);
        more = next.more;
        past = { sentAt: rows.at(-1)?.sentAt, id: rows.at(-1)?.id };
      }
      written = { asked, text: table(rows) };
    } catch (error) {
      message = reason(error);
      render();
      return;
    } finally {
      button.disabled = false;
      button.textContent = w.exportCsv;
    }
  }
  save(`${w.fileName} ${moment(new Date()).slice(0, 10)}.csv`, written.text);
  if (navigator.userActivation?.isActive !== false) written = null;
}

const two = (value) => String(value).padStart(2, "0");
const moment = (at) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())} ${two(at.getHours())}:${two(at.getMinutes())}`;

function table(rows) {
  // A cell that begins like a formula would be one in a spreadsheet: it is kept as text.
  const cell = (value) => {
    const text = typeof value === "number" ? String(value) : String(value).replace(/^([=+\-@\t\r])/u, "'$1");
    return /[",\n\r]/u.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
  };
  const heads = [w.formTitle, w.csvStatus, w.csvRequester, w.formApprover, w.formAmount, w.csvCurrency, w.formReason, w.csvNote, w.csvSent, w.csvDecided,
    w.formWorkspace, w.formPage];
  const lines = rows.map((item) => [item.title, w.statuses[item.status], item.requesterName, item.approverName, item.amount, item.currency, item.reason,
    item.note, moment(new Date(item.sentAt)), moment(new Date(item.actedAt)), item.workspaceName, item.page ? `${location.origin}/pages/${item.page}` : ""]);
  // The mark at its start has a spreadsheet read its letters as they are.
  return `﻿${[heads, ...lines].map((line) => line.map(cell).join(",")).join("\r\n")}\r\n`;
}

// The form of a new request, or of the draft or withdrawn one being finished.
function newForm() {
  const item = draft;
  const title = h("input", { name: "title", required: true, value: item?.title ?? "" });
  const workspace = h("select", { name: "workspace", "aria-label": w.formWorkspace },
    data.places.map((place) => h("option", { value: place.id, selected: place.id === item?.workspace }, place.name)));
  const approver = h("select", { name: "approver", required: true, "aria-label": w.formApprover }, h("option", { value: "" }, w.loading));
  const finder = h("input", { type: "search", name: "approverSearch", placeholder: w.findApprover, "aria-label": w.findApprover, autocomplete: "off", hidden: true });
  const nobody = h("p", { class: "status", "data-nobody-else": true, hidden: true }, w.nobodyElse);
  const total = h("input", { name: "amount", type: "number", min: 0, step: "any", inputmode: "decimal", value: item?.amount ? String(item.amount) : "" });
  const totalName = h("span", {}, w.formAmount);
  const why = h("textarea", { name: "reason" });
  why.value = item?.reason ?? "";
  const error = h("p", { class: "error", role: "alert" });
  const send = h("button", { class: "primary", type: "submit" }, w.send);
  // The page's own workspace, once it is read: the approver is one of its people.
  let of = item?.workspace || workspace.value;
  const place = h("label", { hidden: data.places.length < 2 || Boolean(item?.page) }, w.formWorkspace, workspace);

  let asked = 0;
  const offer = async (text) => {
    const turn = ++asked;
    const { people, more } = await run("people", { workspace: of, text, language: here.language });
    if (turn !== asked) return;
    const chosen = approver.value ? { id: approver.value, name: approver.selectedOptions[0].textContent } : null;
    const shown = chosen && !people.some((person) => person.id === chosen.id) && text ? [chosen, ...people] : people;
    approver.replaceChildren(h("option", { value: "" }, text && !shown.length ? w.noMatch : w.choose), ...shown.map((person) => h("option", { value: person.id }, person.name || person.id)));
    approver.value = chosen && shown.some((person) => person.id === chosen.id) ? chosen.id : "";
    if (text) return;
    finder.hidden = !more;
    nobody.hidden = more || people.length > 0;
    const before = [item?.approver].find((id) => people.some((person) => person.id === id));
    // With one other person there is nothing to choose.
    if (!approver.value) approver.value = before ?? (!more && people.length === 1 ? people[0].id : "");
  };
  const offered = (text) => offer(text).catch((failed) => { error.textContent = reason(failed); });
  let timer = 0;
  finder.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(() => void offered(finder.value.trim()), 200); });
  workspace.addEventListener("change", () => { of = workspace.value; approver.replaceChildren(h("option", { value: "" }, w.loading)); finder.value = ""; void offered(""); });

  // A draft from a page's or a row's menu takes the page's title, its amount and its approver, while it has none of its own.
  const fill = async () => {
    if (!item?.page) return;
    const { found: read, page } = await run("page", { pageId: item.page });
    if (draft !== item) return;
    if (!read) { place.hidden = data.places.length < 2; return; }
    of = page.workspace;
    if (page.currency) totalName.textContent = w.say("formAmountIn", { code: page.currency });
    if (item.title) return;
    if (!title.value) title.value = page.title;
    if (!total.value && page.amount >= 0 && page.amount !== null) total.value = String(page.amount);
    item.approver ||= page.approver === data.me ? "" : page.approver;
  };
  void fill().catch(() => {}).then(() => offered(""));

  const form = h("form", { "data-new-request": true }, h("label", {}, w.formTitle, title), place, h("label", {}, w.formApprover, finder, approver), nobody,
    h("label", {}, totalName, total), h("label", {}, w.formReason, why), item?.page ? h("div", { class: "meta" }, `${w.formPage}: `, pageLink(item)) : null, error,
    h("div", { class: "actions form-actions" }, send, item?.status === "draft" ? discardButton(item) : null));
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    send.disabled = true;
    error.textContent = "";
    try {
      await run("submit", { title: title.value.trim(), approver: approver.value, amount: Number(total.value || 0), reason: why.value.trim(), workspace: of,
        ...(item ? { requestId: item.id } : {}) });
      draft = null;
      tab = "mine";
      message = w.sent;
      await refresh();
    } catch (failed) {
      error.textContent = reason(failed);
      send.disabled = false;
    }
  });
  return form;
}

// The next window of the person's own list, on from the last one shown.
function moreButton(which) {
  const read = async (event) => {
    const button = event.currentTarget;
    button.disabled = true;
    const last = data[which].at(-1);
    try {
      const next = await run("more", { which, past: { at: which === "waiting" ? last.sentAt : last.createdAt, id: last.id } });
      data = { ...data, [which]: [...data[which], ...next.requests], [`${which}More`]: next.more };
    } catch (error) {
      message = reason(error);
    }
    render();
  };
  return h("button", { class: "secondary more", type: "button", "data-more": which, on: { click: read } }, w.showMore);
}

function body() {
  switch (tab) {
    case "new":
      if (!data.allowed || !data.places.length) return [h("p", { class: "empty" }, data.allowed ? w.noWorkspace : w.notAllowed)];
      return [newForm()];
    case "all": return everyPart();
    case "waiting":
      return data.waiting.length ? [...data.waiting.map(waitingItem), ...(data.waitingMore ? [moreButton("waiting")] : [])]
        : [h("p", { class: "empty" }, w.emptyWaiting)];
  }
  return data.mine.length ? [...data.mine.map(mineItem), ...(data.mineMore ? [moreButton("mine")] : [])] : [h("p", { class: "empty" }, w.emptyMine)];
}

function render() {
  root.replaceChildren(h("h1", {}, w.title), h("p", { class: "lead" }, w.lead), counts(),
    h("nav", { "aria-label": w.title }, tabs.map((key) => h("button", {
      type: "button", "aria-current": key === tab ? "page" : false, "data-tab": key, on: { click: () => move(key) },
    }, w[key]))),
    ...[trouble, message].filter(Boolean).map((text) => h("p", { class: "status", role: "status" }, text)), ...body());
}

function go(next) {
  draft = null;
  tab = next;
  render();
}

// The person's own move to another tab: what was said on the last one doesn't follow.
function move(next) {
  message = "";
  go(next);
}

// The titles of the pages untitled drafts are about, read after the list shows.
async function titleDrafts() {
  const ids = [...new Set(data.mine.filter((item) => item.status === "draft" && !item.title && item.page).map((item) => item.page))].filter((id) => !pages.has(id)).slice(0, 20);
  for (const id of ids) pages.set(id, (await run("page", { pageId: id }).catch(() => null))?.page.title ?? "");
  if (ids.length && tab === "mine") render();
}

// The draft a notice or a menu line opens the form at, read with the lists wherever it is in them.
let askedDraft = "";
async function refresh() {
  try {
    data = await run("overview", askedDraft ? { draft: askedDraft } : {});
    trouble = "";
  } catch (error) {
    trouble = `${w.failed} ${reason(error)}`;
  }
  render();
  void titleDrafts();
}

// Where a notice or a menu line opens the app: a tab, or the form at a draft ("new?draft=<id>").
const [opened, asked] = String(here.open ?? "").split("?");
if (tabs.includes(opened)) tab = opened;
askedDraft = new URLSearchParams(asked ?? "").get("draft") ?? "";
await refresh();
if (askedDraft && (draft = data.draft ?? null)) render();
askedDraft = "";
if (data.language !== here.language && !trouble) void run("speak", { language: here.language }).catch(() => {});
