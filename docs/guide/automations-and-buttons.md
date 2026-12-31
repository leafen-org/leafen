# Automations and buttons

<!-- guide-sources:
web/src/components/database/DatabaseAutomationPanel.tsx
web/src/components/database/DatabaseAutomationDialog.tsx
web/src/components/database/automationTriggerConditions.ts
web/src/components/automation/AutomationActionEditor.tsx
web/src/components/automation/automationActionModel.ts
internal/app/database_automation_wire.generated.go
internal/app/database_automation_schedule.go
internal/app/database_automation_delivery_provider.go
internal/app/automation_slack_channels.go
-->

This chapter covers database automations, which run actions when rows
change or on a schedule, and buttons, which run actions when someone presses
them: the Button block on a page and the Button property in a database. It
is for anyone who wants routine changes made for them, and for agents that
set automations up. Formulas used inside actions are described in
[Formulas](formulas.md).

## Make an automation

1. In a database, press **Automations** (the lightning bolt) in the toolbar.
   With no automations yet, the editor opens at once; otherwise the
   **Automations** list opens: press **New automation**.
2. Name the automation at the top; left empty, it is "〈your name〉's
   automation".
3. Choose which rows it watches with **For all pages in 〈database〉**: the
   **Entire data source**, or **Any page in this view** for one of the
   database's views (its filters then decide the rows).
4. Under **When**, press **New trigger** and choose one ([Triggers](#triggers)).
   **Add trigger** adds more, and **When all ▾ triggers occur** chooses
   whether **All** or **Any** of them must happen.
5. Under **Action**, press **New action** and choose one
   ([Actions](#actions)). **Add action** adds more; they run in order.
6. Press **Turn on**. "〈name〉 created" confirms it.

The **Automations** list shows each automation with a sentence that sums it
up ("When Stage set to Complete, set Done to checked"), and **Active** or
**Paused**. The question mark after its heading opens this chapter in a new
tab. Press one to edit it; its menu has **Active** to turn it on or off,
**Edit**, **Duplicate** and **Delete**. **Done** after an edit saves it, and
"〈name〉 updated" confirms it. The list shows the automation changed last
first — saved, or turned on or off — the next time it opens.
Automations is also in **Settings** › **Automations**.

Only people with full access to a database can make or change its
automations; content viewers see "Content viewer access doesn’t let you
create automations." A database in the trash takes no automations.

## Triggers

| Trigger | Runs when |
| --- | --- |
| **Page added** | a row is added to the watched rows |
| A property, under **Property** | that property changes as the condition says |
| **Any property edited** | any property of a watched row changes; adding it replaces the property triggers ("Replace other triggers?") |
| **Every…** | on a schedule |

An automation waits a moment before it runs — about three seconds after an
edit, four after a row is added — and runs once, with the row as it is then:
a number typed digit by digit counts as the number, not as each digit, and a
name typed into a new row counts for the conditions beside **Page added** too,
setting off no property trigger of its own. The conditions are judged by those
values as well, and a value put back to what it was sets off nothing. The wait
starts at the first edit and later ones don't put it off; an edit made once the
automation has run waits for a run of its own.

Rows added by **Merge with CSV** set off **Page added** like any other, unless
the CSV adds more than 5,000 rows: then the import runs none of the database's
automations, and the CSV window says so over **Import CSV**.

A property trigger's conditions depend on its type:

| Property types | Conditions |
| --- | --- |
| Select, Status | the options it is set to (all ticked at first), **Is**, **Is not**, **Is edited**, **Is cleared** |
| Multi-select, Person, Relation | **Contains**, **Does not contain**, **Is edited**, **Is cleared** |
| Number | **=**, **≠**, **>**, **<**, **≥**, **≤**, **Is edited**, **Is cleared** |
| Title, Text, URL, Email, Phone | **Is set to**, **Is not set to**, **Contains**, **Does not contain**, **Starts with**, **Ends with**, **Is edited**, **Is cleared** |
| Checkbox | set to **Checked** or **Unchecked** |
| Date | any edit |

A Status trigger lists its groups and options, with **Any option** at the
top: ticking a group ticks its options, and the trigger reads like
"Stage set to Complete".

### Schedules

**Every…** runs the automation on a schedule rather than for one row:

- presets **Day**, **Weekday**, **Week**, **2 Weeks**, **Month**,
  **3 Months**, **6 Months** and **Year**, or **Every** a number of days (up
  to 365), weeks (up to 99, on chosen weekdays), months (up to 99, on a day
  of the month or a weekday of a week such as "2nd") or years (up to 99);
- **At** a time, or **Around midnight** (between 12 and 3 AM), and
  **Timezone**;
- **Starting** a date, and **Ending**: **Never**, a **Specific date**, or
  after a **Number of runs** (at most 999).

**Next occurrence:** shows when it runs next. A schedule that can never run says "This
automation will never run", its chip goes back to **frequency** (a preset picked
from it starts the schedule afresh), and **Enable** waits until it can run.

Times that pass while the server is off are made up for once: started again
after ten days, it runs a daily automation one time, for the last of the
mornings it missed, and next at its usual time. Only the runs it made count
toward **Number of runs**.

## Actions

The list starts with telling someone (**Tell someone**), then changing and
adding pages (**Change or add**), and archiving comes last. A button's list
goes in the same order, with what only a button does in the middle.

| Action | Does |
| --- | --- |
| **Send notification to…** | sends a notification in Leafen's inbox to people: specific people (up to 20 by name), the people in a Person property, or a **Custom formula**; with a **Message**. Under the message the inbox names the row it ran for, which a press opens |
| **Send mail…** | sends an email, with a subject and body, from the server |
| **Send Slack notification to…** | posts a message to a Slack channel |
| **Edit property…** | sets a property of the row that triggered it: a value, empty, or a **Custom formula**; a Person property can **Replace with…**, **Add…**, **Remove…** or **Toggle…** people |
| **Edit pages in…** | changes rows of a database: all of them, or those matching a filter |
| **Add page to…** | adds a row to a database (this one or another), with property values and optionally a template |
| **Edit page icon…** | sets the icon of the row that triggered it |
| **Define variables** | names values (text, or a formula) that later actions use |
| **Send webhook** | sends the row's properties checked under **Content** as JSON to an address, with custom headers |
| **Run plugin action** | runs an action of an installed page plugin, where a plugin offers one |
| **Archive pages…** | archives rows of a database, all or matching a filter |

A notification reaches the workspace's owners and members, and a guest who can
open the page it is about. Anyone else it names is passed over — someone who
left the workspace, was invited and hasn't come in, had their invitation taken
back or deleted their account — and everyone left gets it; with no one left,
nothing is sent and the run goes on. The action names those of its people who
aren't members under the field where it picks them.

Messages, values and variables can mention the row's properties and these
names: **Whoever triggered** (the person whose edit ran it), **Page creator**,
**Time triggered**, **Date triggered** and **Trigger page**. A scheduled run
has no triggering person or row.

What an automation or a button works out from pages — a formula such as
`Stock - Sold`, people or options it adds to those there — it works out from
what they hold as it writes it. A value someone changed a moment before is
counted, never set back, and two runs at once count one after the other.

**Send webhook**'s address — http or https — must be on the open internet;
an address on this computer or a private network shows "Invalid URL". The **?** after **URL**
opens this section in a new tab. Under **Content**,
**Select all existing properties** checks every property but buttons, which
send nothing; a property added later is sent only once it is checked too. A
database's **Button** property has the same **Content**; a Button block sends
its page with all of its properties. The page goes out as one version of the
Notion-compatible API gives it: a new action's is 2026-12-01, and an action
saved before that keeps 2026-03-11 and says so over its fields, with **Change to
2026-12-01**. What changes for the receiver is a person without a name, whose
`name` is then `null`. An automation takes at
most 5 webhook actions. A workspace owner can turn webhook actions off in the
workspace's settings (**Allow webhook actions in automations**).

**Send Slack notification to…** lists the channels of the Slack connections
the server's administrator set up with the `LEAFEN_AUTOMATION_SLACK_CONNECTIONS`
setting (a JSON object of connection names and Slack bot tokens). Without
one, the action has no channel to choose. **Send mail…** names its **To**,
**Subject** and **Message** fields and sends through the server's own email
(**Server admin → Email delivery**). On a server whose email isn't set
up, the step says so in red and the automation can't be turned on until an
administrator sets it up or the step is taken out.

### When a property changes type

What an action sets a property to, what an action's filter compares it with
and what a condition waits for change type with the property, as its rows'
values do: a filter for the option Done becomes one for the text "Done".
Where the new type has no such comparison, "over 5" on what is now a text for
one, or the rule could take in a page it didn't before, as a row whose words
are no number is empty once its text is one, it stays as it was and asks to be
chosen again: the action's filter turns red ("The type of Amount changed, so
its filter rule needs choosing again. This action won't run until then.") and a
condition's card says "Choose the Amount condition again". Until it is chosen
the action takes in no page, a button that has it says so when it is pressed,
and the condition never comes true. A rule written after the change is the new
type's. An action that edits a page and is left
with no value for the property asks for one too. **Undo** after the change
puts each back as it was.

### When an action fails

An action that can't run marks its step red ("Fix any errors or remove
failing steps…") and the automation can't be turned on until it is fixed. A
running automation that fails is **Paused** with the reason, for example
"An action can't run — it may use a deleted property or database." or "A
notification, email or webhook couldn't be sent after several tries."
Notifications, emails and webhooks are tried up to 5 times, waiting from
30 seconds up to 30 minutes between tries. An automation runs with the
access of whoever last saved or turned it on; if that person can no longer
edit the database, it pauses until someone who can turns it back on. Rows
whose page is shared on its own go by that person's access to each: it
doesn't run for a row they can't open, and leaves a row they can only read
as it is while it changes the others and its other actions go on. For it to
run on every row, someone who can open and edit them all turns it off and
on, or changes it. One
whose email step finds the server's email turned off pauses at once with
that reason. Whoever last saved or turned on a paused automation gets a
notice in their inbox naming it, its database and the reason. One that adds to
or edits a database on another page that can't take changes for a while — its
database is being moved, or its page copied — isn't paused: it waits, and runs
once the page takes changes again.

## Buttons

### The Button block

1. On a page, type `/button` and choose **Button** ("Run several
   steps with one click").
2. Type its name — the settings open with the cursor in it; it shows "New
   button" until you do — and choose its icon.
3. Under **Actions**, press **New action**. A Button block offers
   **Send notification to…**, **Send mail…**,
   **Send Slack notification to…**, **Edit pages in…**, **Insert blocks**,
   **Add page to…**, **Open page, form, or URL**, **Show confirmation**,
   **Define variables**, **Send webhook** and **Archive pages…**. The three
   it has that automations don't:
   - **Insert blocks**: adds blocks you write **Above button**,
     **Below button**, **At top of page** or **At bottom of page**;
   - **Show confirmation**: asks before the next actions run, with a
     **Confirmation message** ("Continue?"), and **Continue** and **Cancel**
     button texts. It asks over whatever is open by then, a page an action
     before it opened too;
   - **Open page, form, or URL**: opens a page, a form or an address. Before
     you type, its list offers the pages you visited lately under **Pages**
     and the forms you opened lately — a form's builder or the form itself —
     under **Forms**; typing searches them all. Only
     the first action can open an address; on a later one the pasted
     address is shown faded and can't be chosen. Resting the pointer on a
     button whose first action opens an address shows, under it, that
     page's title, description and site — a database's **Button** property
     too.
4. Press **Done**.

Whoever reads the page can press its buttons, and each action runs with their
own access, not that of whoever made the button: one that adds a page to a
database runs for everyone who can add pages there, so a page only you edit can
still take everyone's requests. **Insert blocks** needs edit access to the page,
a database's **Button** property edit access to its row, and a plugin's action
being among the people who may use that plugin. A button with an action you
can't do is faded; resting the pointer on it, or pressing it, says which access
to ask for. Nobody presses a button on a published page.

What a press asks, sends and works out is what whoever presses it may read: an
email, a message or a question names no page they can't open, and an action
that needs a property closed to them doesn't run.

A lock keeps nothing from a button or an automation: both change what whoever
runs them can edit, a locked page or database too. Lock a page to keep its text
as it is while its buttons go on working.

Pressing the button runs its actions in order. **Whoever clicked** and
**This page** name the person and the page in its messages and values. When
a webhook it sends doesn't go through, its notice says "Couldn't run the
button" in place of what it made and changed, with which action it was and
why, and it stops there: what the actions before that webhook did stays done,
and the actions after it don't run. An email or a Slack message that isn't
sent stops nothing: a notice beside the button's own names the action and the
reason. On a server whose email isn't set up that is every email action, and
the server's administrator gets a button there that opens the mail settings.
The same holds for a database's **Button** property. For guests, one button
sends at most 10 emails a minute, all of them together: an email over that isn't
sent, and the notice says so. An agent's or an
integration's press is told in the answer's `unsent`, and one saving a button
with an email action such a server can't send is refused with
`LEAFEN_DATABASE_AUTOMATION_EMAIL_OFF`.

`⌘Z` (`Ctrl+Z`) takes a press back whole — the pages it edited, added,
archived or gave an icon, and the blocks it inserted — with the notice still
there or gone, and `⌘⇧Z` (`Ctrl+Shift+Z`) does it again, all but blocks it put
on a locked page, which another press adds; the notice's **Undo** is the same as
`⌘Z`. What someone else changed since stays as they have it, and an
email, a message or a webhook that went isn't taken back or sent again. If a
database it wrote in is one you can't change any more, nothing is taken back
and a notice says so. A button's own settings are changed only in its settings:
`⌘Z` on the page doesn't touch them. An agent or an integration sends the
run's `executionId` again with `undo` or `redo`.

A button changes a row — its values, its icon, whether it is archived —
only where the person pressing it may: a row they can only read stays as it
is, and guests archive nothing. The rest is done, and the notice says how many
pages were left as they were (an agent reads it in the answer's
`effects.left`). A button left with nothing else to do doesn't run.

A button one of whose actions lacks what it needs — what to add or edit, a
property to set, or a formula that can't run — shows ⚠ after its name (a
database's **Button** property, after its column's name), and pressing it
opens its settings instead of running.

Copied, pasted or duplicated together with the database or the page its
actions name, a button works on the copy; copied alone, it goes on working
on the one it named.

The button's block menu (its ⋮⋮ handle) starts with **Color**,
**Click effect** and **Edit icon**. **Click effect** › **Confetti** throws a
burst of paper from the button the moment you press it, before its actions
run and once a press, even when an action asks first; **None**, the default,
shows nothing. The effect is kept with the block, so everyone who presses it
sees it, and it stays still when the computer asks for reduced motion.
**Edit icon** opens the button's icon picker under its handle.

### The Button property

A Button property puts a button in every row of a database. Add it like any
property ([Properties](properties.md#button-button)), then press
**Edit automation** in its column menu to choose its actions, as for a Button
block. Pressing a row's button runs the actions for that row: **This page**
is the row, and **Edit property…** sets one of its properties — choose the
property, then its value. The name at the top of that window is the button's own: every
row's button shows it, and the column keeps its name. Until you give one, the
button shows the column's name.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Automation name | up to 200 characters | Left empty: "〈your name〉's automation". |
| Webhook actions in an automation | 5 | |
| People named in one notification | 20 | A Person property sends to everyone in it. |
| Schedule interval | 365 days, 99 weeks, 99 months, 99 years | |
| Scheduled runs | at most 999 | |
| Delivery tries | 5 | 30 seconds to 30 minutes apart. |
| Trigger values | 100 per condition | |
| Slack connections | 100 | |

## For agents and the API

An agent with the `structure` scope manages a database's automations through
the native API, for example `GET /api/leafen/v1/pages/{pageId}/databases/{databaseId}/automations`
to list them and `POST /api/leafen/v1/pages/{pageId}/databases/{databaseId}/automations`
to make one; `leafen_operations` lists these operations with their contracts,
and `leafen_call` runs them. `GET /api/leafen/v1/pages/{pageId}/buttons/refused`
lists the buttons of a page you can't press, with why. A Button block runs with
`POST /api/leafen/v1/pages/{pageId}/buttons/{blockId}/execute`; its content's
`clickEffect` is `"confetti"` for the burst, left out for none. See
[Building on Leafen](../developers.md#find-the-operations).

## Differences from Notion

- **Send mail…** sends from the server itself, not through a Gmail account,
  and is marked with an envelope.
- A webhook to this computer or a private network is refused, and a button
  that has one opens its settings instead of running.
- An automation's summary names the property a person action changes, and a
  card for a deleted property names the property.
- A button's and an automation's values, filters and conditions change type
  with the property they name.
- People automations can't edit members' own properties (name, about,
  membership type).
- The automations list has no help card about retried triggers.

## Related chapters

- [Formulas](formulas.md)
- [Properties](properties.md)
- [Forms](forms.md)
- [Databases](databases.md)
