# Release lists

Leafen's signed lists sit at the list address (`LEAFEN_RELEASE_LIST_URL` for
test lists; the official address comes with the official key). Once a day a
Leafen server asks whether the release notice changed, and fetches it when it
did:

| File | What it holds | Signed by |
| --- | --- | --- |
| `release-v1.json` | the latest version, whether it is a security release, its notes and upgrade links | the release key |
| `desktop-v2.json` | the latest desktop app and its macOS and Windows files (address, SHA-256, size) | the release key |

The desktop app reads `desktop-v2.json` to update itself, on macOS and
from the Windows zip
([self-hosting](self-hosting.md#the-desktop-app-updates-itself)).

Desktop apps up to 0.7.2 read `desktop-v1.json`. Their Mac app hands the
switch to a helper that macOS stops as it starts, so offered a newer version
it would close at every start instead of opening. That file is no longer
served, so none of them hears of a newer version, the Windows zip neither:
those apps update by installing the new app over the old one, once, keeping
the data folder (on Windows, the new zip from the latest release). The
Windows zip of 0.7.3 to 0.8.0 reads `desktop-v2.json` but only says a newer
version is out, with its download page: it too is replaced by hand once, and
the zip that replaces it updates itself.

The Linux desktop app reads `release-v1.json`, as servers do: it says a newer
version is out and changes nothing itself. Its files are not in
`desktop-v2.json`: an app refuses a list that names a kind of file it doesn't
know, so a Linux file there would stop the Mac's and Windows' updates.

The server sends nothing but a plain GET for the file, asking for it only if
it changed since the notice it holds was issued (`If-Modified-Since`). Without
the internet, or when the file doesn't pass its checks, it keeps the notice
bundled with the release.

## Each file

A file is an envelope around the signed list:

```json
{ "format": "leafen-release-notice/1", "keyId": "…", "payload": "<base64 of the list>", "signature": "<base64 Ed25519 signature of the payload>" }
```

The list inside has `"format": 1` and an `issuedAt` time; a list older than
the one the server already has, or than the one bundled with it, is not taken.

- A list with any field the server doesn't know is refused whole, so nothing
  unreviewed reaches the screen.
- An update notice may link only to Leafen's own release pages
  (`https://github.com/leafen-org/leafen/releases…`), so even a stolen key
  can't send administrators to another download.

## The desktop update list

The desktop list's envelope says `leafen-desktop-release/1` (`desktop-v2.json`
carries the same format as `desktop-v1.json` did). Its list has
`format`, `issuedAt`, `version`, `security`, `notesUrl` (a Leafen release
page) and `assets`. Each asset names:

- its system: `os` (`darwin`, `windows`) and `arch` (`arm64`, `amd64`);
- its `kind`: `app-zip` (the app zipped: the macOS app bundle, or the Windows
  program folder the release's Windows zip holds);
- where it comes from, and its `sha256` and `size`.

Each app takes its own system's file and leaves the others. A list naming
another kind of file is refused whole — by every app since 0.7.3, so the
Windows files carry the same kind. The Microsoft Store's app reads no list:
the store updates it.

A file may come only from Leafen's GitHub releases
(`https://github.com/leafen-org/leafen/releases/download/…`). With
`LEAFEN_RELEASE_LIST_URL` set to a test address, files may also come from
under that address, and macOS's team and notarization checks are left to the
developer.

The release step uploads each system's file to the release, puts each
`app-zip`'s SHA-256 and size into the list (the two macOS zips and the two
Windows zips), and signs it with the release key.
The same step signs every app in `catalog-apps/` and the official app catalog
listing them, each package a file of that release, so the latest release's
`catalog.json` lists all of Leafen's catalog apps, features those
`catalog-apps/featured.json` names and offers new installs none of those
`catalog-apps/retired.json` names ([Apps](apps.md#distribution)).

## The revoked license numbers

`license-revocations-v1.json` beside the lists names the commercial licenses
Leafen revoked (after a refund or misuse), each by the SHA-256 of its license
number in hex, and nothing else:

```json
{ "format": 1, "revoked": ["<sha256 of the license number>"] }
```

It isn't signed and changes only when a license is revoked: a license's term
is in its own signed file. A server reads it only when an administrator or
their agent checks the server's commercial license
([self-hosting](self-hosting.md#commercial-license)), never on its own; an
agent can also read it and look for the hash the license's answer gives
(`revocations.numberHash`).

## Publishing a new format

A server reads only the files of the format it knows. To add a field, publish
the new format under its own name (`release-v2.json`)
**and keep publishing the earlier ones**, filled with what earlier servers
understand. Installed servers stay for years; they keep getting update and
security notices from the files of their own format.

Each release's lists are signed when they're published, with a key kept
encrypted off the repository, and every published list stays public. A
release build trusts only the production key and reads the official address,
both in `internal/app/release_keys_production.go`. A development build trusts
the development key in the source, which signs test lists only, and reads
lists only from `LEAFEN_RELEASE_LIST_URL`.
