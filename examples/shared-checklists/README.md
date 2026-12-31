# Checklists people share by a link

An example app for the [app platform](../../docs/platform-apps.md) that shares
something set up in it: whoever manages the app makes a link to a checklist, and
whoever has the link brings the checklist into their own Leafen.

What to look at:

- `share` in [`leafen-service-app.json`](leafen-service-app.json): what can be
  shared, and the two actions that give it out and take it in,
- `give` and `take` in [`worker/main.go`](worker/main.go): what goes and what
  stays here, and how the people and the files in it are named anew,
- the **Share by link** button in [`ui/app.js`](ui/app.js).

Build it (Go 1.24 or later, Node.js and `zip`) and install `checklists.zip`
under **Settings → Apps → Install from a file**:

```sh
sh examples/shared-checklists/pack.sh checklists.zip
```
