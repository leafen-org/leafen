# Development

Leafen's production artifact is one Go program with an embedded React bundle:
the desktop app on macOS and Windows, and its server alone (`cmd/leafen`) in
Docker and on Linux, which has no desktop app.

## Prerequisites

- Go 1.27
- Node.js 22.12 or later
- npm
- the window's C toolchain: Xcode command line tools on macOS; none on
  Windows, nor for the server alone
- Docker with BuildKit when testing the container

## Build

Run from the repository root:

```sh
npm --prefix web ci --ignore-scripts
npm --prefix web run build
go build -trimpath -buildvcs=false -o dist/leafen ./desktop
```

On Windows, in Command Prompt or PowerShell:

```bat
npm.cmd --prefix web ci --ignore-scripts
npm.cmd --prefix web run build
go build -trimpath -buildvcs=false -o dist\leafen.exe .\desktop
```

`npm.cmd`, because PowerShell's default execution policy refuses npm's
`npm.ps1`; `leafen.exe`, because Go adds `.exe` only to a name it picks itself.

The Web build checks the generated Go/TypeScript contracts and emits
`web/dist`. Go embeds that directory through `web/embed.go`. Leafen is one
program whose entry is `desktop/`, which the Go workspace (`go.work`) ties to
the rest of the source: `dist/leafen` (`dist\leafen.exe` on Windows) opens
the desktop app, and its server's commands (`serve` and the rest) run without
a window. The desktop app is macOS's and Windows'; on Linux, build the server
alone, as the Docker image does:
`go build -trimpath -buildvcs=false -o dist/leafen ./cmd/leafen`, with no C
toolchain. From another system, check the desktop app as Windows
builds it: `GOOS=windows CGO_ENABLED=0 go vet ./desktop`.

These commands build the release, which includes the organization module in
`organization/` and `web/src/organization/` (kept apart from the core, under
the same AGPL-3.0-only license). To build the core alone, build the Web with
`LEAFEN_CORE=1` and Go with `-tags leafen_core`:

```sh
LEAFEN_CORE=1 npm --prefix web run build
go build -trimpath -buildvcs=false -tags leafen_core -o dist/leafen-core ./desktop
```

The core never imports the module; `node scripts/check-organization-boundary.mjs`
checks that.

An app that carries only some of the screens' parts builds the Web with two
more values (`web/scripts/carried-parts.mjs`): `LEAFEN_LOCALE_BUNDLES`, the
language bundles to keep (`locales/<language>/<bundle>.json`, their names
comma-separated, or `all`), each other one built empty; and
`LEAFEN_DOCUMENT_FONTS=off`, which leaves the documents' own faces (the serif
and the monospace) out. Unset, the build carries everything, as the server
and the desktop app take it. The phone apps run no Leafen server: the
desktop package's server and the files that call it are built for computers
alone, and a phone build lays its own files on the package in their place.

## Run the frontend development loop

Start the native API with a disposable data directory:

```sh
go run ./desktop --setup-open=print --dev \
  --dir=./data-dev serve --http=127.0.0.1:8787
```

On Linux, run `./cmd/leafen` in place of `./desktop`. On Windows, write it on
one line, without the `\`.

In a second terminal (`npm.cmd` in PowerShell on Windows):

```sh
npm --prefix web run dev
```

Open `http://127.0.0.1:3000/`. Vite proxies product requests to the native
server. Run `npm --prefix web run build` to refresh the embedded production-style
bundle.

## Static checks

```sh
npm --prefix web run typecheck
npm --prefix web run build
go vet ./...
go vet -tags leafen_noapps ./...
go test ./...
```

`go test ./...` runs the smoke tests (`internal/smoke`, all of them listed in
[CONTRIBUTING.md](../CONTRIBUTING.md#checks)), among them one walk along the
core path with the server program built from the checkout, which needs the
web build first — a server on an empty folder, its first run by commands, a
page and a database through the API, an agent's MCP connection, a backup
restored into a new folder — and the data folders the published versions
made (`internal/smoke/testdata/published`), opened by that program as an
update opens them, with all their data read back. `LEAFEN_SMOKE_BINARY`
names a program built already; `go test -short` skips them. As a version
comes out, its folder is made with its own program
(`TestMakePublishedFolder`, which says how). The public CI
(`.github/workflows/ci.yml`) runs these checks, the third-party notices'
check and the tests of `third_party/ygo`, walks the web screens in a
headless browser in a job of its own (`e2e`), and in another looks for
known vulnerabilities (`node scripts/check-vulnerabilities.mjs`, with
golang.org/x/vuln's `govulncheck` installed): `govulncheck` over the server,
the desktop app and Ygo, which fails on a vulnerability the code calls, and
`npm audit` over the lockfiles and the npm packages the vendored libraries
hold (below), which fails at high or critical, and the crates.io crates of
the Cargo.lock files and of the vendored libraries' WebAssembly looked up in
OSV (RustSec's and GitHub's advisories), which fails on a vulnerability and
lists a crate that is only unmaintained or unsound. A finding is
fixed by updating what it names; one that doesn't reach Leafen, or has no
fixed version yet, is kept in `scripts/vulnerability-exceptions.json` with
the reason, and is listed without failing.

The repository contains product source and build-time contract generators.
Only files inside this repository participate in the product build.

## Wire contracts

Files under `contracts/` are the shared Go/TypeScript wire authority. Scripts
under `scripts/generate-*-wire.mjs` generate both declarations. Do not hand-edit
a generated file or change only one language's view of a payload.

The messenger, the drive and the office editors speak their originals' APIs
(Slack's Web API, Google Drive's) to their screens. A resource's calls are
written once, with the original's own names, in
`contracts/<service>-<resource>-wire.json`, and one generator,
`scripts/generate-service-wire.mjs`, writes every such contract's Go records
into the service's package and its `*Wire.generated.ts` into the service's
screens (`messenger-web/src`, `drive-web/src`, `office-web/src`): the
methods' names, what each answers, its live events and the records they are
made of. A record may hold another contract's of the same service (a
conversation its newest message, a file its permissions, a shared drive its
creator): the Go shares one package and the TypeScript imports it from that
contract's file. The messenger's screens read a contracted method's answer as
its contract types it (`callMethod` in `messenger-web/src/api.ts`), and its
server answers with the generated records (`slackapi.Answer`); what it passes
on inside itself as a JSON object (a message on the live line, in an app's
event) is made from the record too (`slackapi.Fields`). The drive's server
answers with its records as well, a request's `fields` keeping some of a
record's fields at any depth (`internal/drive/v3/wire.go`), and the drive's
and the office's screens read a file, who has it, the requests for access to
it and a shared drive as the drive's contracts type them.

The Web build runs each generator with `--check`. To change a contract, update
the neutral contract, run its generator without `--check`, and then repeat the
complete build.

## Schema migrations

Schema changes are ordered migrations. The first is the schema baseline
(`internal/app/schema_baseline.go`): the schema the migrations up to version
831 left, kept in `internal/app/schema_baseline.json` and applied in one step,
which records it as version 831. The migrations after it are
in `internal/app/schema_migration_definitions_NNNN.go` files, each named by the
first version it holds (832, 967, 969, …) and joined in that order by
`productMigrations` in `internal/app/schema_migration_definitions.go`. A new
one goes at the end of the last file with the next version, and its checksum is
a constant beside it; a new file starts at a migration's version, is joined at
the end of `productMigrations`, and leaves the files before it as they are. An
existing data root applies the ones it lacks, one by one.

A new data root takes them all in one step: the new data roots' baseline
(`internal/app/schema_baseline_fresh.go`) holds what the schema baseline and
every later migration leave on a fresh database, kept in
`internal/app/schema_baseline_fresh.json`, and the new data root records each of
those migrations as applied. Run one by one, every `ALTER TABLE` has SQLite read
the whole schema again, which made a first start take seconds. A new migration
has it stamped again, which runs the migrations one by one on a fresh database
in a scratch folder, records what they leave, and checks that a fresh database
given the stamp comes out the same before writing it:

```sh
go run ./cmd/leafen-schema-baseline -stamp
```

It builds the server, so run it after a Web build. Until it's stamped again the
Web build fails (`scripts/check-schema-baseline.mjs`), and a new data root takes
the stamp as far as it reaches and runs the later migrations one by one. Where
two branches each added a migration and stamped it, stamp it again after
merging them.

The schema baseline stays as it is: adding a migration changes nothing in it.
The instance export policy's schema version follows the last migration: run
`node scripts/generate-schema-migration-impact.mjs --write`, which the Web build
checks. A migration that adds a table the instance export carries
(`internal/app/instance_product_export_policy.go`) puts the export's change
tracking triggers on it with `trackInstanceProductExportSourceRevisions` once it
has created the table. The Web build fails when the schema baseline file isn't
the one the Go code names. To check that it still fits this build's
PocketBase, that a fresh database takes it and the later migrations one by one
and passes their checks, and that a fresh database given the new data roots'
baseline is the same — `sqlite_master` and every table, row for row, but for
times and what each server makes its own:

```sh
go run ./cmd/leafen-schema-baseline
```

The baseline replaces PocketBase's own `users` table and collection, and holds
them as PocketBase made them when it was recorded. A PocketBase update that
changes them stops a new data root's start instead of losing the change: update
the baseline's statements for it, then record what they replace again with
`go run ./cmd/leafen-schema-baseline -write`, and stamp the new data roots'
baseline again. A migration that takes out or
reshapes something the baseline made names it in `schemaBaselineRetired`
(`internal/app/schema_baseline_standing.go`), whose check otherwise holds every
later migration to the baseline's tables, columns, indexes and triggers.

Data whose schema history runs migration by migration from version 1, made by a
Leafen from before the baseline, is not opened: the start, `leafen doctor` and
every restore refuse it with that reason and leave it as it is
(`internal/app/schema_history_refusal.go`).

## App SDK

`sdk/app/` is the app SDK, licensed under Apache-2.0 (its own `LICENSE`), as
are `contracts/`, `examples/` and `bench/` (each with its `LICENSE`); the rest
of Leafen is AGPL-3.0-only (`LICENSE`, `NOTICE`). The SDK's
built files are generated and committed: after changing `sdk/app/src/index.ts`
run `node scripts/generate-app-sdk.mjs` (the Web build checks it), and after
changing the app manifest's Go structure run `go run ./cmd/leafen-app-schema`
for the manifest's JSON Schema and TypeScript types (`--check` fails when they
are stale). The Go worker helper `sdk/app/go` and the example's worker are
separate Go modules; check them with `go vet ./...` there, also with
`GOOS=wasip1 GOARCH=wasm`.

The built-in apps' package files are in `internal/app/builtinapps/` and their
workers' sources in `builtin-apps/<app>/worker/` (each its own Go module); a
catalog app's folder, `catalog-apps/<app>/`, holds both, its worker's source
in `worker-source/` (`leafen app build` packs the folder as it is; the Office
Editor, which takes files from elsewhere in the source, packs with its
`build-package.mjs`). After changing a worker, or the Go helper `sdk/app/go`
the workers build on, run `node scripts/build-builtin-apps.mjs` and raise each
changed app's `version`
(`--check` fails when the committed `workers/main.wasm` differs; the web
build runs it among its checks). The wasm matches only from the same Go release, so each worker is built
with the release its `go.mod` names — its `toolchain` line, else its `go`
line's release — which Go fetches when the machine has another — and that
release may not be older than the server's own (`go.mod`): the script fails
on a worker left behind, whose app then needs a new `version`. The app
SDK's screen module isn't copied into the built-in apps' folders: the
executable keeps `sdk/app/dist/index.js` once and each built-in app with a
screen holds it in its package as `ui/leafen-app-sdk.js`. A catalog app's
package comes from its folder alone, so the script copies it there.
An installed version is fixed by its fingerprint, so a changed app — the SDK
changed included — needs a new `version`.

## UI source ownership

`web/src/` is the only executable React product source. Product surfaces retain
Leafen's established behavior, structure, styles, accessibility, keyboard
handling, and responsive states and reach the server only through typed native
adapters.

A change to an established surface belongs in `web/src/` and must keep its
direct style, asset, locale, focus, and error-state dependencies coherent.

The documents' screens (`web/`), a service's own screens (`messenger-web/`,
`drive-web/`, `office-web/`) and the frame an installed app's screen opens in
(`platform-web/`) are web apps of their own, each with its own design, and none imports
another's code. What they truly share lives in `shared-web/src/`: TypeScript
and CSS that each app builds with its own packages, so they import none but
React and the icons' (below), which an app that takes such a file depends on. It holds the sign-in this browser keeps on the
server, with its renewals and its end (`authSessionStore.ts`); requests to the server as that person
(`signedInRequests.ts`), with the one line a service's screen goes to the
sign-in screen by once the server no longer takes the login, or holds it to
its first steps (a password to choose, 2-step verification),
`signInAnewOnceEnded()`; the sign-in side's addresses, the way there with
nobody logged in, `leaveForSignIn()`, and the one way a
service's screen logs the person out, `openSignOut(place)` from the press
(`commonSignIn.ts`);
which server the page works with (`serverOrigin.ts`); turning push to this
browser on and off — the permission, the subscription of the service worker
that shows it and the server's keeping of it for the person signed in, with
a service's name when it wants its own pushes alone (`desktopPush.ts`); the generated sign-in
wire types (`authWire.generated.ts`, from `contracts/auth-wire.json`); the
languages and which one a person reads (`languages.ts`) — each app loads its
own words for it; how a screen reads a text file it draws or brings in, whose
letters may be in UTF-8, UTF-16 or Korean CP949 (`readText.ts`); what a
service keeps on the person's device for when the server doesn't answer, and
whose it is (`keptByServices.ts`: a service that keeps something is a line of
its list, and a logout, an account's deletion and a login the server ended
take it away, what was changed there and not sent only once the person is
asked); and the declarations of the faces the server bundles, a
sheet a face (`faces/`, generated with the documents' by
`web/scripts/vendor-typography-fonts.mjs`; a face only a service's screens
draw, the messenger's Lato, is in none of the documents' sheets). The server serves the faces' files
once, for every app, at `/fonts/leafen/`: an app draws a face by importing its
sheet, its build leaving those addresses as they are
(`build.rolldownOptions.external`) and its development server passing them on
to a Leafen server. The documents keep importing these by their earlier names under
`web/src/`, each of which hands the shared one on.

It holds, too, Leafen's one set of icons for the services' screens
(`icons.tsx`): Phosphor's glyphs (`@phosphor-icons/react`, the release the
documents' own icons draw from), each named for what it shows or means, at
the original service's size for its place, in the regular weight with the
fill for a chosen or on state only, their lines heavier below 18px as the
documents' small marks are, in the text's colour. A service keeps the
original service's icon places and draws each from this set; it never
imports Phosphor itself. The set imports React and Phosphor, which come from
the app that builds it: each service's `vite.config.ts` takes them from its
own folder (`resolve.dedupe`), and each app's `tsconfig.json` reads their
types there (`paths`).

`node scripts/check-web-app-boundaries.mjs`, part of the web build, fails
when an app imports another app's code, when a service's screens import
anything but their own folder and the shared one, or Phosphor, when a shared
file imports anything outside it but the packages the set imports, when an
app takes a shared file without depending on the packages it imports, when
the apps lock Phosphor at different releases, and when an app's screens call
the browser's clipboard themselves rather than the shared one way
(`shared-web/src/copyText.ts` for a text, `copyParts.ts` for a picture, rich
text or a text still being made — it also works over plain http, where the
browser's clipboard is missing); the documents' editor keeps its own way for
what it copies of a page (`web/src/lib/clipboard.ts`).

A service's screens are built with the service's own packages, never the
documents': `npm --prefix messenger-web ci` and then
`npm --prefix messenger-web run build` make `messenger-web/dist`, which the
server embeds and serves under `/messenger/`;
`npm --prefix drive-web ci` and `npm --prefix drive-web run build` make
`drive-web/dist`, served under `/drive/`, and
`npm --prefix office-web ci` and `npm --prefix office-web run build` make
`office-web/dist`, the office's pages — each kind's home and the editors
around the engines the program carries (`catalog-apps/office-editor` and
`builtin-apps/hwp-viewer`, served by `internal/drive/engine_packages.go`) —
served under `/office/` beside it. `npm --prefix platform-web ci` and
`npm --prefix platform-web run build` make `platform-web/dist`, the frame the
app platform draws each installed app's screen in, served under `/a/` when the
server runs the platform. A tree without such a build still builds the server;
that service's pages then say the build isn't there.

## Third-party notices

`web/notices/` holds the license notices of everything Leafen is distributed
with: the packages bundled into the web clients (every web app's), the fonts
they draw in, the Go modules linked into the executable and into the desktop apps, and the
libraries in the built-in
apps' screens the executable carries — one
file per edition, each naming only what that edition holds.
`THIRD-PARTY-NOTICES.txt` is Leafen's with the app platform;
`THIRD-PARTY-NOTICES-noapps.txt` is a build tagged `leafen_noapps` (the Mac
App Store's), which carries no app runtime and, of the built-in
apps, only the PDF reader its file preview uses. The executable embeds its
edition's file and serves it at `/THIRD-PARTY-NOTICES.txt` (the login
screen's foot and settings' This device link it beside the source and the
license for everyone — AGPL-3.0's section 13 — and the server admin page's version
line beside the source; `web/embed.go`, `web/src/components/LegalNotice.tsx`), the
container image copies it to `/usr/share/licenses/leafen/` and the packaged
executables carry it beside `LICENSE` and `NOTICE`. After changing a
dependency, run `node scripts/generate-third-party-notices.mjs` (it needs the
web build, `web/node_modules`, another web app's `node_modules` —
`messenger-web/`, `drive-web/`, `office-web/` — when it bundles a package the documents'
screens don't, and the Go module cache); `--check` fails when a committed
file is stale, and the script stops on a license it can't name, for review.

Code copied or closely followed from another project — its code, not only
its idea — needs that project's notice as much as a package does, and no
dependency brings it in. Where the project publishes a package, depending on
the package is simpler: its notice then comes with it. Otherwise, in the same
change: put the project's name, version, address and the files the code came
from, its copyright line and its license text at the head of the file that
holds the code (`web/src/lib/confettiBurst.ts` is an example); keep the
license as that release has it in `web/vendor-licenses/<name>-<version>.LICENSE`;
add a line naming the project, its version and address and where the code is
now to `adaptedCode()` in `scripts/generate-third-party-notices.mjs`, which
lists it under "Leafen's screens (code adapted from other projects into the
web client)" in both notices files — code in the program's Go source to
`adaptedProgramCode()` beside it, listed under "The Leafen program (code
adapted from other projects into its Go source)", its license kept in
`web/vendor-licenses/` too; and run the script to write them again. Data
taken into a generated file (the formulas' date words, from moment's locale
files) goes the same way, its notice written at the file's head by its
generator. Data kept in a JSON file, which takes no comment (the emoji
picker's words, the time zone lists' city names), names its source and
license in a field its generator writes, and `bundledData()` in the same
script lists it under "Leafen's screens (data bundled into the web
client)".

The libraries kept in the tree as their projects published them rather than
through npm — the file preview's document engines, pdf.js, rhwp — sit once
each in a `vendor/<name>-<version>/` folder with their licenses, and
`scripts/vendored-libraries.json` lists every one: its version, where it was
taken from with that file's SHA-256, the npm packages it holds and the
crates.io crates its WebAssembly names (both of which the
known-vulnerability check looks up) and the folder's own SHA-256. The web
build checks the list (`node scripts/check-vendored-libraries.mjs`); after
updating a library, put its new version and source in the list and run the
script with `--write` for the folder's SHA-256 and its crates.

## Documentation site

`docs/` and `MCP.md` are published at https://leafen.org/docs, one set of
pages per minor version, each read from that version's newest release tag
(`vX.Y.Z`) when the site is built; a release brings its documents along, and
the files here are the only copy. Write them for GitHub: relative links
between documents and pictures under `docs/` work the same on both, and a
link to any other file of this repository opens it on GitHub at that
version's tag. The site's frame (its Docusaurus setup, sidebar and styles)
is kept with the leafen.org pages, outside this repository.

## Release builds

A release is built with the production signing keys in
`internal/app/release_keys_production.go` (`leafen_release`), which also names
the address the [release lists](release-lists.md) are published under and the
[official app catalog](apps.md)'s address and list key; a release build
without the keys refuses to start, and a development build names none of
them. Publishing, pushing and uploading happen only when the maintainer
decides to release. The app store editions (the Microsoft Store's, the Mac App
Store's and the phone apps') are Leafen's own, released by Leafen as the
copyright holder under each store's terms; contributions come under the
[contributor license agreement](../CLA.md) for this.

Before each release, check the base framework's security fixes: PocketBase's
changelog since the version `go.mod` names and the advisories published for
it, beside the CI's known-vulnerability job ([how Leafen takes PocketBase's
updates](architecture.md#dependencies-and-pocketbase-updates)).

A release is one commit of this repository's `main` whose files are exactly
the ones checked before it: the commit's tree is compared with the checked
tree before the push and again at the tag. In this order:

1. The maintainer builds the desktop packages from that commit on their Mac
   and signs them there ([Desktop packages](#desktop-packages)); the commit
   may be made before it is pushed.
2. The maintainer pushes the commit to `main`, then the tag `v<version>`
   (web/package.json's version) on it. The tag push runs the
   [release image workflow](#docker-image), which builds, signs and pushes
   the Docker image to the GitHub Container Registry on GitHub Actions; the
   maintainer then copies that image, by its digest, to Docker Hub.
3. The maintainer makes the GitHub release at that tag with the desktop
   packages, the official app catalog's files and their
   [checksums](#checksums).

### Checksums

A release carries `SHA256SUMS`, the SHA-256 of each of its other files, in
the format `sha256sum` writes:

```sh
node scripts/release-checksums.mjs --out dist/release/SHA256SUMS <each file the release carries>
```

The script refuses two files of one name, as a release holds one of each.

To check a downloaded file, in the folder that holds it and `SHA256SUMS`:
`sha256sum --check --ignore-missing SHA256SUMS` on Linux, `shasum -a 256
--check --ignore-missing SHA256SUMS` on macOS, and on Windows compare
`Get-FileHash <file>` (PowerShell) with its line.

### Desktop packages

After the web builds — the documents' and each service's (`messenger-web`,
`drive-web`, `office-web`, `platform-web`), which the app's own server
serves — `node scripts/package-desktop.mjs --target <os>-<arch>`
writes the system's files to `dist/desktop` and prints each one's kind,
SHA-256 and size for the [desktop update list](release-lists.md#the-desktop-update-list).
macOS gets two: the zipped app (`app-zip`), which the app updates itself from,
and the disk image people download (`dmg`). Windows gets the program folder
zipped (`app-zip` too), which people download and the zip updates itself
from; `--msix` adds the Microsoft Store's package (`msix`), which the store
updates. The package is a release build
(`leafen_release`) of web/package.json's version; `--development` packages a
development build (version `0.10.0-dev`) instead, which starts without the
production keys, to try the steps.

`--check` makes no package and needs no web build: it runs the same steps
with empty stand-ins for the programs Go compiles, signs and zips nothing, and
writes what each package carries beside its program — the app's Info.plist
and entitlements, the disk image's window, the MSIX's manifest — into a
temporary folder it removes after. The web build runs it for each package,
with the other release scripts (`scripts/check-release-scripts.mjs`), so a
mistake in them stops the build rather than a release.

The server inside says which commit it was built from and what changed since
the build before it. A release names the public repository's commit it is
published as: from a checkout of the public repository that is HEAD; from
another checkout, `--commit <rev>` names it — a commit whose files are this
checkout's (its tree is HEAD's), which may be made before it is pushed. A
release from a checkout that has the public repository as a remote, with HEAD
not on it and no `--commit`, is refused.

On macOS the app is signed with the hardened runtime and
`desktop/build/darwin/entitlements.plist`, whose one entitlement lets the app
platform's WebAssembly runtime run the code it compiles (without it the app
worker is killed when an app runs). A release is signed with a Developer ID
and notarized by Apple. Once, on the Mac that builds, with the Apple Developer
Program account:

1. In Xcode › Settings › Accounts, add the account, then under **Manage
   Certificates** add a **Developer ID Application** certificate. It goes into
   the login keychain, and `security find-identity -v -p codesigning` lists it
   as `Developer ID Application: <name> (<team ID>)`.
2. Make an app-specific password for the Apple Account (account.apple.com ›
   Sign-In and Security), and keep the notarization login in the keychain
   under a profile name; the command asks for the password:

   ```sh
   xcrun notarytool store-credentials leafen-notary --apple-id <Apple Account email> --team-id <team ID>
   ```

Then for each release, for `darwin-arm64` and `darwin-amd64`:

```sh
LEAFEN_MAC_SIGN_IDENTITY="Developer ID Application: <name> (<team ID>)" \
LEAFEN_MAC_NOTARY_PROFILE=leafen-notary \
  node scripts/package-desktop.mjs --target darwin-arm64
```

Apple notarizes the app, whose ticket is stapled before it is zipped, and
then the signed disk image, stapled too; each takes a few minutes. The script
prints each verdict with its submission id (`xcrun notarytool log <id>
--keychain-profile leafen-notary` shows Apple's log of it), and a refusal
prints Apple's log at once. To check a disk image as a downloaded one is
checked:

```sh
xcrun stapler validate dist/desktop/leafen-desktop-<version>-darwin-arm64.dmg
spctl --assess --type open --context context:primary-signature -v dist/desktop/leafen-desktop-<version>-darwin-arm64.dmg
```

`spctl` says `accepted` and `source=Notarized Developer ID`. Without
`LEAFEN_MAC_SIGN_IDENTITY` the app is signed ad hoc, and without
`LEAFEN_MAC_NOTARY_PROFILE` it isn't notarized: the script says so, and macOS
warns when a downloaded copy opens.

### Microsoft Store package

On Windows targets, `--msix` also writes the Microsoft Store's package
(`msix`): the same program with full trust, with
`desktop/build/windows/AppxManifest.xml` and the icons beside it. Its console
program goes in as `leafen-desktop-console.exe`, which the manifest's alias
names `leafen-desktop`: Windows runs no program inside a package by its path,
so a terminal and an agent run the app's commands by that name. The store
signs it, so it carries no signature of ours. The packer is `makemsix` from
Microsoft's open-source [msix-packaging](https://github.com/microsoft/msix-packaging),
built once with pack support (CMake and Ninja; a few minutes):

```sh
git clone --depth 1 https://github.com/microsoft/msix-packaging.git
cd msix-packaging
cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=MinSizeRel -DMSIX_PACK=on \
  -DUSE_VALIDATION_PARSER=on -DXML_PARSER=xerces -DUSE_MSIX_SDK_ZLIB=on \
  -DMSIX_SAMPLES=off -DMSIX_TESTS=off -DMACOS=on -DCMAKE_OSX_ARCHITECTURES=arm64 \
  -DCMAKE_TOOLCHAIN_FILE="$PWD/cmake/macos.cmake"
cmake --build build
```

`build/bin/makemsix` stays where it was built (it finds its library there);
put it on `PATH` or name it in `LEAFEN_MAKEMSIX`. Then, for `windows-amd64`
and `windows-arm64`, with the identity from Partner Center (the app's
Product management › Product identity):

```sh
LEAFEN_MAKEMSIX=<msix-packaging>/build/bin/makemsix \
LEAFEN_MSIX_IDENTITY_NAME=<Package/Identity/Name> \
LEAFEN_MSIX_PUBLISHER="<Package/Identity/Publisher>" \
LEAFEN_MSIX_PUBLISHER_DISPLAY_NAME="<Package/Properties/PublisherDisplayName>" \
  node scripts/package-desktop.mjs --target windows-amd64 --msix
```

Without them the package has a development identity (`CN=Leafen
Development`), which installs only on a test machine that trusts a test
certificate of that name — signed there with the Windows SDK's `signtool`.
The package's version is the release's with a fourth number, 0, as the store
asks; `LEAFEN_MSIX_VERSION` (four numbers, the last 0) sets it on its own when
the store needs a package above one it already has, say `0.1.1.0` after
`0.1.0.0`, while the program keeps the release's version. Inside the package
the app:

- keeps its data where the program does unpackaged, `%APPDATA%\Leafen`
  (the server's data in `local`). Windows would otherwise put new files there
  in the package's own storage and remove them with the app; the manifest
  leaves that folder outside it (`unvirtualizedResources`, a restricted
  capability Partner Center asks the reason for: the person's workspace must
  stay when the app is removed, where the same program keeps it). Removing the
  app leaves the data.
- opens at login by the manifest's startup task, behind its window, in place
  of the Run key; the "Open at login" switch turns it on and off, and
  Windows' Settings › Apps › Startup lists it.
- doesn't update itself: the store does, and the app's update switch isn't
  shown. A version the zip fetched into the same data folder is left to the
  zip.
- opens `leafen:` links.

### Docker image

The release image is built on GitHub Actions by this repository's
[release image workflow](../.github/workflows/release-image.yml), which a
pushed tag `v<major>.<minor>.<patch>` starts:

1. It refuses a tag whose version isn't web/package.json's or whose commit
   isn't on `main`. It checks out that commit with its history and writes the
   server's build stamp (`scripts/stamp-build.mjs`): the commit and the
   commits before it.
2. It builds the Dockerfile at that commit for `linux/amd64` and
   `linux/arm64`, with `leafen_release` and the tag's version, and without a
   build cache. BuildKit attaches each platform's SBOM, which lists the
   image's packages and the web build's npm packages the server embeds, and a
   provenance attestation (`mode=max`), which names this repository, the
   commit and the build's parameters. The one image index goes to
   `ghcr.io/leafen-org/leafen` as `:<version>`, and as `:latest` when it is
   the highest release, so a fix released for an older version leaves
   `latest` where it is.
3. A second job signs the index with
   [cosign](https://github.com/sigstore/cosign), keyless: the signing
   certificate, which Sigstore records in its public transparency log, names
   the workflow at the tag and the commit. The job then verifies the
   signature as anyone can, and checks that the provenance names this
   repository and the commit and that each platform has an SBOM.

Each job has only the permissions it uses: the build reads the repository
and pushes packages, and only the signing job gets the identity token that
signing needs. Each action is pinned to a commit, and the workflow uses no
secret: it signs in to the GitHub Container Registry with its own token,
which the package must let write (the package's settings, **Manage Actions
access**, give this repository the Write role). To build a tag again, run the
workflow with the tag as its ref: `gh workflow run release-image.yml --ref
v<version>`.

Docker Hub's `docker.io/leafenorg/leafen` gets the same image index: once the
workflow has passed, the maintainer copies it by its digest, `docker buildx
imagetools create -t docker.io/leafenorg/leafen:<version>
ghcr.io/leafen-org/leafen@<digest>`, and as `:latest` too when ghcr's
`latest` is that index. A copy of one index keeps its bytes, so the copy has
the same digest, the same two platforms' images and the same SBOM and
provenance.

To check a release image, with cosign 3 (from 0.2.1; earlier images aren't
signed), on the GitHub Container Registry, which holds the signature:

```sh
cosign verify ghcr.io/leafen-org/leafen:0.10.0 --certificate-identity https://github.com/leafen-org/leafen/.github/workflows/release-image.yml@refs/tags/v0.10.0 --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

An image pulled from Docker Hub is checked there by its digest:
`docker buildx imagetools inspect docker.io/leafenorg/leafen:0.10.0` shows it,
and `cosign verify ghcr.io/leafen-org/leafen@<that digest>` with the same two
options checks it. `--certificate-github-workflow-sha <commit>` also checks
the commit the tag names. `docker buildx imagetools inspect ghcr.io/leafen-org/leafen:0.10.0
--format '{{json .Provenance}}'` shows the provenance, and `--format '{{json
.SBOM}}'` the SBOM.

When the workflow can't run, `scripts/publish-image.sh` builds the same
image on the maintainer's computer and pushes it to the GitHub Container
Registry as `:<version>` and `:latest`, with the same SBOM and provenance but
no signature, and it is copied to Docker Hub the same way. Docker's builder
must build for several platforms at
once: Docker Desktop's does, and Docker Engine's with the containerd image
store (the default since Engine 29); otherwise make one with `docker buildx
create --use --driver docker-container --driver-opt network=host` (the host's
network, to reach a registry on the same machine). The two platforms' Go
builds run at once and need more than 8 GiB of the builder's memory together.

Once, sign Docker in to the GitHub Container Registry with a token that may
write packages, for example the GitHub CLI's:

```sh
gh auth refresh --scopes write:packages
gh auth token | docker login ghcr.io --username <GitHub user> --password-stdin
```

Then, once the release's commit is pushed and tagged `v<version>`:

```sh
scripts/publish-image.sh
```

The script fetches the tag from the public repository (`--source` names
another) and builds in a fresh checkout of the commit it names, whose origin
is the public repository: the image's provenance attestation, its source and
revision labels and the server's build stamp all name that repository and
commit, and the image holds that commit's files alone, whatever the checkout
the script runs from holds. The image's source label links the package to
the repository. After the first push, make the package public in its
settings on GitHub (the organization's **Packages**), so `docker compose up
-d` pulls it without logging in.

To try the procedure without publishing, push a development build of the
checkout as it is (its provenance names no repository or commit) to a
registry of your own and run it from there:

```sh
docker run -d --name registry -p 127.0.0.1:5000:5000 registry:2
scripts/publish-image.sh --development --image 127.0.0.1:5000/leafen
LEAFEN_IMAGE=127.0.0.1:5000/leafen:0.10.0-dev docker compose up -d
```
