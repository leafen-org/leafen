# Apps on the app platform

Apps of Leafen's own for the app platform (`internal/platform`), each a
service of its own beside the pages, the messenger and the drive. The page
plugins Leafen comes with are in `catalog-apps/` and keep their own format.

`sh platform-apps/pack.sh briefing <out.zip>` builds an app's worker and packs
it; `leafen platform-app sign` signs the package.

An app with a `data/` folder has its migrations there, a file a step in the
order of their numbers; `pack.sh` puts them in the manifest. A step that went
out never changes: a later one is added.

`worker/host.go`, the `worker/host_*.go` beside it and `ui/leafen.js` are the same in
each app: the app platform's SDK (`sdk/platform/worker/*.go.txt`, `sdk/platform/ui/leafen.js`),
how a worker reaches the platform's host functions and how a screen talks to
its page. An app whose screen joins rooms has `ui/leafen-room.js` beside it, and one with a
document people change together `ui/leafen-doc.js` too. `sh platform-apps/check-sdk.sh` says which copy isn't the SDK's, and
`pack.sh` packs an app only while its copies are; a new SDK is copied into
each app, with a new version of it.
