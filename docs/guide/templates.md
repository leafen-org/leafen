# Templates

<!-- guide-sources:
web/src/components/sidebar/AddPageWindow.tsx
web/src/components/database/DatabaseStarterGallery.tsx
web/src/components/database/DatabaseStarterCustomizer.tsx
internal/app/database_starter_templates.json
web/src/components/editor/SpecialBlockContent.tsx
web/src/locales/en/sidebar.json
web/src/locales/en/blockItem.json
-->

This chapter covers starting a page from a template, and the ways to reuse a
page you made. A database's own row templates and repeating rows are in the
Database templates chapter ([Databases](README.md#databases)); buttons are in
the Automations and buttons chapter there.

## The add window's templates

The add window — **Add new** at the end of a short sidebar section, or
**New** › **Database** — lists **Templates**
under **Empty page**, **Empty database** and **Existing data sources**. Each
template makes a database, ready to use:

| Template | What it is for | Starts with the views |
| --- | --- | --- |
| **Tasks Tracker** | "Stay organized with tasks, your way." | **All Tasks**, **By Status**, **My Tasks** (and **Checklist** to add) |
| **Projects** | "Run projects from kickoff to wrap-up." | **By Status**, **All Projects**, **Gantt** (and **My Projects**) |
| **Meeting Notes** | "Turn meetings into action." | **Table** |
| **Document Hub** | "Your team’s documents, written together in one place." | **All Docs**, **My Docs** (and **By Category**) |
| **Brainstorm Session** | "Spark new ideas together." | **All Ideas**, **By category** (and **Top Ideas**) |
| **Goals Tracker** | "Set team goals and follow their progress." | **All Goals**, **By Status**, **My Goals** (and **By Team**) |
| **CRM** | "Track companies, their contacts and the tasks for each." | **Pipeline**, **All companies**, **All contacts**, **All Tasks**, **My Tasks** |

Adding to a teamspace, the window lists last the templates the teamspace
already holds: those its full-page databases at its top were made from (one
renamed still counts; one moved into a page or to the trash no longer does).
For your private pages the templates keep the order above. An empty page's
**Database** window does the same for the place it picks, or, for a page
inside another, lists last the templates the page it is in already holds.
A search lists what it finds in the order above.

**CRM** makes one database of three data sources, **Companies**, **Contacts**
and **Tasks**, each related to the companies both ways: a contact's or a
task's **Company** and a company's **Contacts** and **Tasks** show each other,
whichever side you set. A contact has a **Job title**, an **Email** and a
**Phone**. Its views keep at least one of each source.
The **Pipeline** board heads each stage with the sum of its companies'
**Estimated value** in place of the count; press the sum to pick another
calculation or the count.
Made in your language, CRM reads as a database you set up yourself: its dates
in the language's full form, its amounts in the currency of the language's
region (won for Korean), its task statuses named as a new status property's.
A company's logo goes in as its page icon (**Upload**), which its table shows
beside the name.

To use one:

1. Choose the template. **Customize** it: "Select features to turn on or off"
   — each feature adds properties, for example **Priority**, **Task type**,
   **Effort level** and **Description** (on) and **Updated at**, **Past due**
   and **Attach file** (off) for Tasks Tracker. The preview on the right
   follows your choices. Choose **Continue**.
2. "Choose which views 〈database〉 starts with": turn views on or off, and
   choose **Done**.
3. The database opens with a few sample pages, their dates set around today.
   **Get started** at its foot offers **Delete sample pages** and
   **Customize**, and for Tasks Tracker and Goals Tracker **Tour** too (a
   short walk through its buttons).

**Add to** at the top of the window chooses where the database goes, and the
**Search** field filters the window. It lists the place the window opened at
first, then **Private** and your teamspaces: **New** › **Database**
opens at **Private**, a teamspace's **Add new** at that teamspace. A
database for your team goes in a teamspace; a workspace without one offers
**Private** alone (Settings › **Teamspaces** › **New teamspace**, see
[Workspaces and members](workspaces-and-members.md)).

## Reuse a page of your own

Leafen has no gallery of page templates. To start from a page you made:

- **Duplicate** it from its page menu, then rename and fill in the copy
  ([Pages](pages.md#move-copy-and-lock));
- make a **Button** whose step **Insert blocks** adds the same blocks wherever
  it is pressed ([Editor blocks](editor-blocks.md#button-button));
- in a database, make it a row template, which every new row can start from
  (the Database templates chapter, under [Databases](README.md#databases)).

In a row template or a button's blocks, **@** offers **Today**, **Now** and
**Me**: they are filled in with the date, the time or the person when the
template is used ("When duplicated").

A published page can be copied by its visitors into a workspace of their
own when **Duplicate as template** is on in its site settings
([Sharing and permissions](sharing-and-permissions.md#publish-to-the-web)).
That copy stays on your server. For people whose Leafen is on another one,
[share it by a link](sharing-by-a-link.md).

## Template blocks from Notion

A page imported from Notion may hold an old Notion template button. It shows
as a button with its name; pressing it adds a copy of the blocks it holds
above it ("Template added"). The menu does not make new ones; a **Button**
does the same and more.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Templates in the add window | 7 | Each makes a database; CRM's has three data sources. |
| Sample pages | 3 in Tasks Tracker | **Delete sample pages** removes them. |
| Template mentions | **Today**, **Now**, **Me** | Filled in when the template is used. |

## For agents and the API

- `notion-create-database` with `database_type` `tasks` or `projects` makes a
  database with the properties of those templates.
- `notion-update-page` with `apply_template` applies a database's row
  template to a page.
- `notion-duplicate-page` copies a page you use as a template; follow it with
  `notion-get-async-task`.
- See the [MCP reference](../../MCP.md).

## Differences from Notion

- The add window offers the database templates, but no template gallery.
- Notion's own CRM template is one database of deals; Leafen's CRM keeps
  companies, their contacts and their tasks as three related data sources.
- A template's tour names the buttons as they are on the screen.
- The templates Notion also has keep its forms in every language — dates as
  12/24/2026, a budget in US dollars, the Korean task status "Done" — while
  CRM, which Notion's add window lacks, follows your language.

## Related chapters

- [Pages](pages.md)
- [Editor blocks](editor-blocks.md)
- [Databases](README.md#databases)
