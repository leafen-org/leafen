# Making a messenger app with a coding agent

These are instructions for a coding agent that a person asked to make an app
for the messenger of their Leafen server. Follow them in order, and ask the
person whenever a step needs them.

Leafen's messenger answers Slack's Web API, so an app written for Slack works
with it once it is pointed at the server instead of at Slack. The person's
message names the server, such as `https://leafen.example.com`: the messenger's
Web API is at `https://leafen.example.com/messenger/api/` followed by a
method's name, such as `chat.postMessage`.

## 1. Connect to this Leafen

Install the Slack CLI (`slack`) if it is not installed, from Slack's own
instructions, and log it in to the server, not to Slack:

```sh
slack login --apihost https://leafen.example.com/messenger
```

It prints a command, `/slackauthticket <ticket>`. Ask the person to send it as
a message in any channel or direct message in their messenger, to select
**Confirm** in the window it opens, and to tell you the challenge code shown
next. Type that code into the CLI. A ticket waits 15 minutes and is traded once.

## 2. Ask a few setup questions

Ask the person, briefly:

- What the app should do: answer as an agent when it is mentioned or sent a
  direct message, or answer a slash command and the messages of a channel.
- What it is called. App names take letters, numbers, spaces, dashes and
  parentheses, 35 at most.
- Which of their workspaces it is for, where they are in more than one.

## 3. Create and run a starter agent

Make the project with `slack create`, choosing the starter that fits what the
person asked, and give its manifest (`manifest.json` or `manifest.ts`) the name
they chose. Keep its functions running on the server with
`"function_runtime": "slack"` in the manifest's `settings`; then

```sh
slack deploy
```

sends the code to the server, which runs it, and installs the app in the
workspace. `slack env add` sets a variable the code reads. Each run is shut in:
its `fetch` reaches the messenger's API and the `https` addresses of the
domains the manifest lists in `outgoing_domains`, and nothing else.

To run the code elsewhere instead — with Bolt, say — make the app from its
manifest, generate an app-level token with the `connections:write` scope in
the app's **Basic Information**, run it in Socket Mode and point the SDK's Web
API address at `https://leafen.example.com/messenger/api/` (Bolt for
JavaScript: `clientOptions.slackApiUrl`; Bolt for Python: the `base_url` of
its `WebClient`).

Tell the person the app is ready, and how to try it: mention it in a channel
it is in, or send it a direct message. What each run did is in
`slack activity`.

The messenger's chapter of the guide, [Apps and bots](guide/messenger.md#apps-and-bots),
says what else an app can do there.
