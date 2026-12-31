# Views

<!-- guide-sources:
web/src/components/database/DatabaseViewLayoutOptions.tsx
web/src/components/database/DatabaseViewSettingsPanel.tsx
web/src/components/database/queryProjection.ts
web/src/components/database/boardViewModel.ts
web/src/components/database/databasePersonalQuery.ts
web/src/components/database/NativeDatabaseViewMount.tsx
web/src/components/database/ChartSettingsPanel.tsx
web/src/components/database/DatabaseDashboardWidgets.tsx
web/src/lib/dashboardLayout.ts
internal/app/database_view_limit.go
contracts/content-graph-wire.json
-->

This chapter covers a database's views: adding one, the eleven layouts, and
the filters, sorts, groups and other settings a view keeps. It is for anyone
who wants to see the same rows in different ways, and for agents that make
or change views through MCP. Making a database is in
[Databases](databases.md) and its columns in [Properties](properties.md);
the form layout is described in [Forms](forms.md).

## Add a view

A database's views are the tabs above its rows.

1. Press **+** after the last tab (**Add view**), which shows while the
   pointer is over the tabs. **Add a new view** lists
   **Table**, **Board**, **List**, **Gallery** and **Feed** under **One by
   one**, **Calendar**, **Timeline**, **Map**, **Chart** and **Dashboard** under
   **By date, place or number**, then **Form**, and
   **New data source**, which adds a data source with a view of its own.
2. Choose a layout. The view is added and its settings open under
   **New view**: a name field ("View name"), the layouts to switch between,
   the layout's options and its **Source**.
3. Type a name and press **Done**, at the end of the settings; the panel
   then shows the view's **View settings**, which **✕** closes. A view left
   without a name shows its layout's name on its tab ("Chart"); a form view
   is named "Form builder", and the first view of a database made through
   MCP "Default view".

A database holds at most 100 views.

Pressing a view's tab while it is open opens its menu: **Copy link to view**,
**Add view to sidebar**, **Display as** (**Text and icon**, **Text only** or
**Icon only**, for you alone), **Rename**, **Edit view**, **Source**,
**Duplicate view** and **Delete view**. Drag a tab to
reorder the views.

## View settings

**Settings** in the database toolbar opens **View settings**, the view on
screen's own under **This view only**:

| Setting | What it does |
| --- | --- |
| View name and icon | the tab's name and icon |
| **Filter** | which rows show |
| **Sort** | the order of the rows |
| **Group** | splits the rows into groups by a property |
| **Layout** | the layout and its options (below, under each layout) |
| **Property visibility** | which properties show, with how many show; drag to reorder |
| **Conditional color** | colors rows or values that match rules |
| **Copy link to view** | copies an address that opens this view |

Changes to a view are saved for everyone who opens it, with one exception:
on a database other people can open, filters and sorts you change apply for
you alone at first. The filter bar then says "Only you see these filters and
sorts until they're saved for everyone.", with **Reset** and
**Save for everyone**; **More save options** has **Save as new view**. On a
database only you can open, they save at once.

### Filter

1. Press **Filter** in the toolbar and choose a property. A filter pill
   ("Bed") is added under the toolbar, with **+ Filter** beside it.
2. Choose the condition (for example **Is**, **Contains** or **Is empty**)
   and the value. The pill then reads like "Bed: North".

A pill's **⋯** menu has **Add to advanced filter** and **Remove filter**.
**Add advanced filter** adds a list of rules that all (**And**) or any
(**Or**) must match; **Add filter rule** adds a copy of the last rule,
ready for its new value, and **Add filter group** a group that holds rules
of its own and joins them the other way from the group it sits in (**Or**
inside **And**). A group can hold
one more group, and that one rules only. A filter given through the API
nests one group less: its top **and** or **or** can hold another, and that
one conditions only.

The conditions depend on the property type:

| Property types | Conditions |
| --- | --- |
| Title, Text, URL, Email, Phone, and a formula that gives text | **Is**, **Is not**, **Contains**, **Does not contain**, **Starts with**, **Ends with**, **Is empty**, **Is not empty** |
| Number, ID, and a rollup that counts or sums | **=**, **≠**, **>**, **<**, **≥**, **≤**, **Is empty**, **Is not empty** |
| Select, Status | **Is**, **Is not**, **Is empty**, **Is not empty** |
| Multi-select, Person, Created by, Last edited by, Relation | **Contains**, **Does not contain**, **Is empty**, **Is not empty** |
| Date, Created time, Last edited time | **Is**, **Is before**, **Is after**, **Is on or before**, **Is on or after**, **Is between**, **Is relative to today**, **Is empty**, **Is not empty** |
| Checkbox | **Is**, **Is not**: **Checked** or **Unchecked** |
| Files & media, Place | **Is empty**, **Is not empty** |

A date filter takes a day you pick or type, or a day relative to today
(**Today**, **Tomorrow**, **Yesterday**, **One week ago**,
**One week from now**, **One month ago**, **One month from now**), or a range
like **Past**, **Next** or **This** with a number of **Days**, **Weeks**,
**Months** or **Years**. "Filter will update with the current date." A
rollup's filter also chooses whether **Any**, **None** or **Every** related
value has to match.

A Select or Multi-select filter by an option that was deleted stops filtering:
its pill goes, and the view shows what its other filters leave. It is still
kept, and is back once the property has an option of that name again. A Status
filter by an option that is gone goes on, names the option and shows no page,
until you choose another. A button or an automation that looks for a deleted
option finds no page by it, so it never edits more than before.

A filter whose property became another type stops filtering too where it says
something the new type hasn't, "Stage is Done" on what is a text now: the view
shows every page the other filters leave, and the filter is back once the
property has its type again. "Is empty" goes on by any type, and a text's
filter as the text becomes a URL, an email or a phone. The API and agents read
such a view the same way.

### Sort

Press **Sort** in the toolbar, choose a property and a direction
(**Ascending** or **Descending**; for a checkbox
**Sort unchecked → checked** or **Sort checked → unchecked**). **Add sort**
adds another, applied when the ones before it tie; drag a sort to reorder
them. **Delete sort** removes them all. A column's menu has
**Sort ascending** and **Sort descending**.

Text sorts the way your screen's language orders it: numbers inside text by
their value ("a9" before "a10"), a letter's case aside, and on a Korean screen
Hangul before Latin letters. The API and agents get Unicode's default order,
where Latin letters come first. Rows with no value come last either way.

### Group

**Settings** › **Group** › **Group by** chooses the property. Then:

- **Sort** orders the groups: **Manual** (drag them), or by value;
- **Hide empty groups**;
- **Groups** lists every group with a pin, to keep it first, and an eye, to
  hide it (**Hide all**, **Show all**). An eye also brings back an empty group
  **Hide empty groups** left out. The list goes by the rows the search and
  filters leave, so a group they empty is listed with the hidden ones. The
  first eye you press on a view just grouped keeps each group as the list
  shows it then, so a shown group stays — with its way to clear the search or
  filter — when a search or filter leaves it empty, and a hidden one stays
  hidden when its rows return; under **Manual** that press keeps the list's
  order too, shown groups first. From then on, and once **Show all**, **Hide
  all** or **Hide empty groups** has been used, an eye changes its own group
  alone: a crossed-out eye shows the group and keeps it while a search or
  filter leaves it empty.
  With sub-items on, a sub-item shown under its parent sits in its top row's
  group and counts there, and the list goes by the rows the sub-item option
  shows;
- a Status property groups by **Option** or **Group** (**Status by**);
- a Date groups by **Day**, **Week**, **Month**, **Year** or **Relative**
  (**Date by**), with **Start week on**;
- a Text groups by **Exact** value or **Alphabetical** first letter
  (**Text by**);
- a Number — or a formula or rollup that gives numbers — groups by **Unique**
  value or **Range** (**Number by**), with **Group range** and **Group every**.

A board can also **Sub-group**, splitting each column into rows.
**Remove grouping** ends it, and **Learn about grouping** under it opens this
section in a new tab.

### Conditional color

**Settings** › **Conditional color** › **New color setting** colors the rows
(or cards) whose values match a rule: choose a property, a condition, a value
and a color, and under **Apply to**, the **Entire row** or only
**This property**. **Add another** adds a rule.

### Open pages in and load limit

Most layouts have **Open pages in**: **Side peek** (the default; the page
opens beside the view), **Center peek** (a window over the view) or
**Full page**. A table, board, list, gallery, timeline, chart and map have a
**Load limit** — how many rows show before **Load more**: 10, 25, 50 or 100.
Left unchosen, a table, list and gallery show 50 rows at first, a board 25
cards in each column, and a feed 10 posts; each **Load more** then shows 50
more (a board 20 in each column), or as many as the chosen limit.

## Layouts

### Table (`table`)

Rows and columns. Its layout options are **Show vertical lines** (on),
**Show page icon** (on), **Wrap all content** (off), **Open pages in** and
**Load limit**. Each column's width is dragged at its edge, and its menu has
**Freeze**, **Hide**, **Wrap content** and **Calculate**. **Calculate** shows
a value under the column: **Count all**, **Count values**,
**Count unique values**, **Count empty**, **Count not empty**,
**Percent empty**, **Percent not empty**, and by type **Sum**, **Average**,
**Median**, **Min**, **Max**, **Range**, **Earliest date**, **Latest date**,
**Date range**, **Checked**, **Unchecked**, **Percent checked**,
**Percent unchecked**, or for a status **Count per group** and
**Percent per group**. A column's counts can be shown as "99+" above 99
(**Show large counts as 99+**, each column's own; picking a calculation for
the column turns it off). A grouped table shows 25 rows in each group at first and 50 more at
each **Load more**.

### Board (`board`)

Cards in columns, one column for each value of the property it groups by.
A new board groups by the first Status property, else the first Select,
Person, Multi-select or Relation property, in the order the properties are
listed; a board can group by any property a table can. Without one, it says "No group property", and its
**Add a group property** opens the view's properties to add one. Its layout options are
**Show page icon**, **Wrap all content**, **Group by**, **Color columns**
(each column tinted with its option's color; on), **Open pages in**, and the
card options:

- **Card preview**: **None**, **Page cover**, **Page content** or a Files &
  media property;
- **Card size**: **Small**, **Medium** (the default) or **Large**;
- **Fit media**, when there is a preview;
- **Card layout**: **List** or **Compact**, whose
  **Compact card settings** choose the properties that take a line of their
  own (**Full line display**).

Dragging a card to another column changes its value. A column's **⋯** has
its name, color and **Delete group**. On a database's own page a column
draws more cards as you scroll; elsewhere it ends in **Load more**: 25 cards
at first and 20 more each time. Leaving an empty new card removes it.

Each column's head shows its count of cards. Pressing it chooses what every
head shows in its place: **Count all**, or one of a table column's
calculations (**Calculate** above) over a property you pick, such as the
**Sum** of an amount. **Hide aggregation** in a column's **⋯** hides it in
every column, and **Show aggregation** brings back the count.

### List (`list`)

A plain list of rows with their properties at the end of each line. Its
layout options are **Show page icon**, **Directly edit page name** (a press
on a name edits it instead of opening the page; off), **Open pages in** and
**Load limit**.

### Calendar (`calendar`)

Rows on a month or week calendar by a date. It needs a Date, Created time or
Last edited time property; without one it says "A calendar view needs a date
property to show anything." Its layout options are **Show page icon**,
**Wrap page titles**, **Show calendar by** (the date property),
**Show calendar as** (**Month**, the default, or **Week**),
**Show weekends** (on) and **Open pages in**. **Today** and the arrows move
the calendar; **No date** lists the rows without a date — "Click a page or drag
it onto the calendar to date it." A calendar view can't be added to the sidebar.

### Timeline (`timeline`)

Rows as bars on a time line, by a date. It needs a date property, like the
calendar. Its layout options are **Show page icon**, **Show timeline by**,
**Separate start and end dates** (with two date properties or more; then
**Start date** and **End date**), **Show table** (a table of the rows beside
the bars, with **Table properties**), **Open pages in** and **Load limit**.
The zoom is **Hours**, **Day**, **Week**, **Bi-week**, **Month**,
**Quarter**, **Year** or **5 Years**; changing it keeps the time in the
middle of the bars where it is. Dragging a bar or its ends changes the
dates. With **Structure and source** › **More settings** › **Dependencies** on, arrows between bars show
which rows block others, and moving one row can shift the rows that depend on
it (**Shift & maintain time between items**, **Shift only when dates
overlap** or **Do not automatically shift**, and **Avoid weekends**). Shifting
only when dates overlap pushes the edited row's successors later and pulls its
predecessors earlier, each moved row going on the same way only; when the
shifts would come back around a loop of links to a row they came from, no row
shifts and the edited row alone takes its new dates. Drag
from the dot at a bar's end to another bar to link them: once the line reaches
a bar it stays on it until it reaches another, and letting go anywhere but
**New** links to that bar. Let go on **New** under the bars and a row starts
there, linked after the bar you dragged from (moved past it when its dates
would overlap and the shift setting says so). On a phone or
tablet a finger scrolls the timeline, a tap opens a bar's row and **New**
opens the new row's page with its name ready to type: bars are moved and
linked with a mouse or trackpad. The
timeline reopens where you left it, in this browser.

### Gallery (`gallery`)

Rows as cards in a grid. Its layout options are **Show page icon**,
**Wrap all content**, **Open pages in**, **Load limit** and the card options
a board has (**Card preview**, **Card size**, **Fit media**,
**Card layout**). A card's preview is 16:9 of its width.

### Form (`form`)

A form whose answers become rows of the data source. See [Forms](forms.md).

### Chart (`chart`)

A chart of the rows. **Edit chart** (or **Settings**) opens its settings:

- **Chart type**: **Vertical bar**, **Horizontal bar**, **Line**, **Donut**
  or **Number**;
- **Y axis**: **What to show** (**Count**, a calculation such as **Sum** or
  **Average** of a number property, or — with the title on the X axis —
  each row's own **Value** of one) and **Group by** (to split each bar; none
  while each row is drawn on its own);
- **X axis**: **What to show** (the property to group rows by, or the title
  to draw each row on its own), **Sort by** and **Omit zero values** — a
  horizontal bar chart's two axes change places;
- **Scale**: **Range** (**Auto** or **Custom**, with **Min** and **Max**) and
  **Reference line** (up to 10 lines, each with a **Value**, **Label**,
  **Style** and **Color**);
- **Style**: **Color** (**Auto**, **Colorful**, **Colorless** or one color)
  and **More style options**, such as **Height**, **Grid line**,
  **Axis name**, **Legend**, **Data labels**, **Smooth line**,
  **Gradient area** and **Cumulative**;
- **Source**, **Filter**, **View archived pages** and **Save chart as…**,
  which shows the picture and offers **Copy as PNG**, **Download PNG** and
  **Download SVG**.

**Learn about charts**, at the end of a chart's settings, under **Edit chart**
on its **Layout** screen and in a new chart's window, opens this section in a
new tab.

A new chart counts rows by the first Status, Select or Multi-select property;
with none, by the first Date, Person or Number; with none of those either, by
the first property it can group by at all, such as a checkbox or text, the
title last, each time in the order the properties are listed. A chart with
nothing to group by says
"Nothing to chart yet". Pressing a bar shows its rows. Picking the title on
the X axis draws each row as a bar of its own, as tall as its value of the
first number property by name; picking another property after it counts the
rows again.

### Map (`map`)

Rows as pins on a map, by a Place property (**Map by**). Without one it says
"Add a Place property to plot database rows". Its layout options are
**Show page icon**, **Map by**, **Open pages in** and **Load limit**, and its
settings have **Height** (**Small**, **Medium**, **Large** or
**Extra large**). The map's tiles come from the tile server the server's
administrator set, by default OpenStreetMap. Rows without a place are listed
under **No place**. A map view can't be added to the sidebar.

### Dashboard (`dashboard`)

Charts, tables, lists and other views side by side, each a widget showing a
data source of its own. **Edit** (or **Edit dashboard** on an empty one)
lets you add, move and resize widgets: **Add to row**, **Add to new row**,
**Resize widgets**, **Move to row above**, **Move to row below**,
**Move left**, **Move right** and **Snap to view height**. A dashboard just
made, from a view tab's **+** or from `/`, opens ready for editing, its first
widget's place showing. A dashboard holds up to 12 widgets, 4 in a row. A widget's menu has **Duplicate** and
**Delete**. **Done** ends editing. A dashboard's settings have
**Show icons in heading**.

### Feed (`feed`)

Rows as posts, one under another, each showing its page's content, its
comments and how many people viewed it. Its layout options are
**Show page icon**, **Wrap properties**, **Show author byline** (on),
**Open pages in** and **Load limit**. It shows 10 posts at first, then
**New page** in the posts' column and **Load more** across the view.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Views in a database | 100 | Dashboard widgets don't count. |
| First rows shown | table, list, gallery 50; board 25 per column; feed 10 | **Load limit** chooses 10, 25, 50 or 100. |
| Board **Load more** | 20 more cards in each column | |
| Grouped table | 25 rows a group, then 50 more | |
| Dashboard widgets | 12, 4 in a row | |
| Chart reference lines | 10 | |
| Card size | Medium | |
| Open pages in | Side peek | |

## For agents and the API

- `notion-create-view` adds a view to a database, as a tab (`database_id`,
  the database's address), or as an inline linked view at the end of a page
  (`parent_page_id`). It takes the data source (`data_source_id`, its
  `collection://` address), a `name` and a `type`; its `configure` sets
  filters, sorts, grouping and display in the view language, which the MCP
  resource `notion://docs/view-dsl-spec` describes. For example, a board of
  one bed's tasks by stage, where Bed is a Select and Stage a Status:
  `type` `board` with `configure`
  `FILTER "Bed" = "North"; GROUP BY "Stage" BY OPTION`. The answer gives the
  view's `view://` address.
- A database that holds two or more data sources of its own, or held them
  before, takes no view of another database's: `notion-create-view` refuses
  it, and `parent_page_id` puts the view on the page in a linked view of its
  own ([Data sources](databases.md#data-sources)).
- `notion-update-view` changes a view's name, filters, sorts, grouping or
  display, only what it is given; `CLEAR` removes a setting.
- `notion-query-data-sources` with `mode` `view` reads a saved view's rows
  under its filters and sorts:
  `{"data": {"mode": "view", "view_url": "view://…"}}`.
- `notion-fetch` on a `view://` address reads a view's settings.
- Every view tool takes a view the same ways: its `view://` address, as
  `notion-fetch` writes it (with or without `{{ }}` around it), its ID, or a
  page's address with `?v=` as the screen's link gives it.

See the [MCP reference](../../MCP.md#notion-compatible-tool-surface), and
[view links](../../MCP.md#view-links) for showing a view outside Leafen.

## Differences from Notion

- A database page's address always names the view on screen.
- A timeline reopens where you left it without writing that into the view,
  so opening it shows nobody an edit.
- A new chart picks its first property in the order the properties are
  listed.
- A number chart's heading reads as words, such as "Hours sum".
- A saved chart picture carries no "made with" mark.
- Leaving an empty new board card removes it.
- The map's tiles are the ones the server's administrator chose,
  OpenStreetMap's by default.
- The calendar and timeline block menu has no "clear dates" line, which did
  nothing in Notion.
- A form view's form is described in [Forms](forms.md).

## Related chapters

- [Databases](databases.md)
- [Properties](properties.md)
- [Formulas](formulas.md)
- [Forms](forms.md)
- [Sprints](sprints.md)
