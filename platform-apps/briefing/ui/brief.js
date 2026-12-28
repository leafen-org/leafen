// Daily Briefing's screens: the page (the briefing and the morning notice's
// settings), the side panel beside any page and the block in a page. The
// briefing and the settings are the app's worker's, run as the person.
import { context, on, openPage, recall, remember, resize, run } from "./leafen.js";
import { formatDay, fullDay } from "./dates.js";
import { wordsIn } from "./words.js";

const here = await context;
const place = document.body.dataset.place;
const w = await wordsIn(here.language);
// Its words for days near today are the app's own, as its other words are.
const reader = { locale: here.language, dateFormat: here.dateFormat, dateWords: w.days };
document.documentElement.lang = here.language;
document.title = w.title;
const look = ({ theme }) => { if (theme) document.documentElement.dataset.theme = theme; };
look(here);
on("context", look);
const root = document.getElementById("app");

function h(tag, attributes = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attributes)) {
    if (key === "on") for (const [event, handler] of Object.entries(value)) node.addEventListener(event, handler);
    else if (value !== undefined && value !== null && value !== false) node.setAttribute(key, value === true ? "" : String(value));
  }
  node.append(...children.flat().filter((child) => child !== null && child !== undefined && child !== false));
  return node;
}

function item(entry, meta) {
  return h("li", {}, h("a", { href: "#", "data-page": entry.pageId, on: { click: (event) => { event.preventDefault(); openPage(entry.pageId); } } },
    h("span", { class: "title" }, entry.title || "—"), h("span", { class: "meta" }, meta)));
}

// A section counts all it has, though its list holds fewer.
function list(kind, label, entries, meta, limit, total) {
  const shown = limit ? entries.slice(0, limit) : entries;
  return h("section", { "data-section": kind },
    h("h2", { "data-kind": total ? kind : "none" }, label, h("b", {}, String(total))),
    total ? h("ul", {}, shown.map((entry) => item(entry, meta(entry))),
      total > shown.length ? h("li", { class: "meta" }, w.more(total - shown.length)) : null) : h("p", { class: "empty" }, w.nothing));
}

// A task's due and the briefing's day are calendar days, taken as that day
// wherever the screen is; a mention's moment is shown on the day it is here.
function calendarDay(text) {
  const day = /^(\d{4})-(\d{2})-(\d{2})/u.exec(text ?? "");
  return day ? new Date(Number(day[1]), Number(day[2]) - 1, Number(day[3])) : null;
}

function momentDay(text) {
  const moment = text ? new Date(text) : null;
  return moment && !Number.isNaN(moment.getTime()) ? moment : null;
}

const dayLabel = (day) => (day ? formatDay(day, reader) : "");

function headDay(day) {
  if (!day) return "";
  return !reader.dateFormat || reader.dateFormat === "full" || reader.dateFormat === "relative" ? fullDay(day, reader, true) : formatDay(day, reader);
}

const due = (entry) => [dayLabel(calendarDay(entry.due)), entry.database].filter(Boolean).join(" · ");

async function settingsCard() {
  const current = await run("settled", { language: here.language });
  const enabled = h("input", { type: "checkbox", name: "enabled", checked: current.enabled });
  const hour = h("select", { name: "hour" }, Array.from({ length: 24 }, (_, value) =>
    h("option", { value, selected: value === current.hour }, w.hourLabel(value, String(value).padStart(2, "0")))));
  const weekdays = h("input", { type: "checkbox", name: "weekdays", checked: current.weekdays });
  const status = h("p", { class: "status", role: "status" });
  const save = h("button", { class: "primary", type: "button", "data-save": true, on: { click: async () => {
    status.textContent = "";
    try {
      await run("keep", { enabled: enabled.checked, hour: Number(hour.value), weekdays: weekdays.checked, language: here.language });
      status.textContent = w.saved;
    } catch (error) { status.textContent = error.message; }
  } } }, w.save);
  return h("section", { class: "settings", "data-settings": true }, h("h2", {}, w.settings),
    h("label", {}, enabled, w.enabled), h("label", {}, w.hour, hour), h("label", {}, weekdays, w.weekdays), save, status);
}

async function render() {
  const reading = run("today").then((briefing) => ({ briefing }), (error) => ({ error }));
  // The day's briefing as it last was here, drawn at once; what is read takes its place.
  const last = await recall("today");
  if (last && calendarDay(last.date)?.toDateString() === new Date().toDateString()) draw(last);
  const { briefing, error } = await reading;
  if (error) {
    root.replaceChildren(h("p", { class: "status", role: "alert" }, `${w.failed} ${error.message}`));
    return;
  }
  void remember("today", briefing);
  draw(briefing, place === "index" ? await settingsCard() : null);
}

function draw(briefing, settings = null) {
  const { counts } = briefing;
  const missing = !briefing.allowed ? h("p", { class: "status", role: "status" }, w.notAllowed)
    : !briefing.workspaces ? h("p", { class: "status", role: "status" }, w.noWorkspace)
    : briefing.missing ? h("p", { class: "status", role: "status" }, w.failed) : null;
  const mentionMeta = (entry) => [entry.preview !== entry.title ? entry.preview : "", dayLabel(momentDay(entry.at))].filter(Boolean).join(" · ");
  const mentionItems = briefing.mentions.map((entry) => ({ ...entry, title: entry.title || entry.preview }));
  if (place === "block") {
    root.replaceChildren(...[missing,
      h("div", { class: "counts", "data-counts": true }, h("span", {}, `${w.overdue} `, h("b", {}, String(counts.overdue))),
        h("span", {}, `${w.today} `, h("b", {}, String(counts.today))), h("span", {}, `${w.mentions} `, h("b", {}, String(briefing.unread)))),
      h("ul", { "data-block-list": true }, [...briefing.overdue, ...briefing.today].slice(0, 5).map((entry) => item(entry, due(entry))))].filter(Boolean));
    // The block is as tall as what it lists.
    resize(Math.max(64, Math.ceil(document.body.getBoundingClientRect().height)));
    return;
  }
  const limit = place === "panel" ? 6 : 0;
  root.replaceChildren(...[
    // Beside a page, the panel already names the app.
    place === "index" ? h("h1", {}, w.title) : null, place === "index" ? h("p", { class: "lead" }, `${headDay(calendarDay(briefing.date))} · ${w.lead}`) : null,
    missing,
    list("overdue", w.overdue, briefing.overdue, due, limit, counts.overdue), list("today", w.today, briefing.today, due, limit, counts.today),
    list("soon", w.soon, briefing.soon, due, limit, counts.soon), list("mentions", w.mentions, mentionItems, mentionMeta, limit, briefing.unread),
    briefing.undated ? h("p", { class: "meta" }, w.undated(briefing.undated)) : null,
    settings,
  ].filter(Boolean));
}

await render();
