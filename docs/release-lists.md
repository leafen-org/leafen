# Release lists

Once a day a Leafen server asks whether two small signed lists at the list
address changed, and fetches them when they did (`LEAFEN_RELEASE_LIST_URL` for
test lists; the official address comes with the official keys):

| File | What it holds | Signed by |
| --- | --- | --- |
| `release-v1.json` | the latest version, whether it is a security release, its notes and upgrade links | the release key |
| `sponsors-v1.json` | Leafen's own line and the sponsors, each with its share (name, logo, slogan, share) | the sponsor list key |
| `desktop-v2.json` | the latest desktop app and its macOS and Windows files (address, SHA-256, size) | the release key |

The desktop app also reads `desktop-v2.json` to update itself, on macOS and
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

The server sends nothing but a plain GET for each file, asking for it only if
it changed since the list it holds was issued (`If-Modified-Since`). Without
the internet, or when a file doesn't pass its checks, it keeps the lists
bundled with the release.

## Each file

A file is an envelope around the signed list:

```json
{ "format": "leafen-release-notice/1", "keyId": "…", "payload": "<base64 of the list>", "signature": "<base64 Ed25519 signature of the payload>" }
```

The sponsor list's envelope says `leafen-sponsor-list/1`. The list inside has
`"format": 1` and an `issuedAt` time; a list older than the one the server
already has, or than the one bundled with it, is not taken.

- A server trusts each key for its own file only: the sponsor list key can't
  make an update notice.
- A list with any field the server doesn't know is refused whole, so nothing
  unreviewed reaches the screen.
- An update notice may link only to Leafen's own release pages
  (`https://github.com/leafen-org/leafen/releases…`), so even a stolen key
  can't send administrators to another download.

## The sponsor list

No screen shows the list yet: the sponsor list and the row at the bottom of
Home that will show it come in a later update
([People backing Leafen](sponsors.md)).
The list's format stays as it is meanwhile.

```json
{ "format": 1, "issuedAt": "…",
  "house": { "url": "https://…", "share": 9000 },
  "sponsors": [{ "id": "example", "name": "Example", "logo": "data:image/png;base64,…", "share": 1000,
    "slogan": { "language": "en", "text": { "en": "…", "ko": "…" } } }] }
```

- Shares are whole numbers out of 10,000 and add up to 10,000. Leafen's own
  line has at least 500 (5%) and no sponsor more than 3,333 (a third). A
  hundredth of a percent is fine enough that a sponsor's share moves by less
  than 0.01% when rounded, and whole numbers add up exactly. Whoever makes the
  list rounds each sponsor's share down and gives the remainder to Leafen's
  line, so neither limit is crossed.
- The list carries no amounts ([People backing Leafen](sponsors.md)) and no
  sponsor address: a credit links to `https://leafen.org/go/<id>`.
- A slogan names the language it was written in and its text in each language
  it has, that one among them. Each text is one line no wider than 60 narrow
  characters, where a wide one (Korean, Chinese, Japanese) counts as two, with
  no control characters, link or address (a scheme, `www.`, a dot before a
  domain ending, an `@`).
- A list's sponsors show for 45 days from its `issuedAt`, the bundled list's
  too; after that only Leafen's own line shows. The list is published again
  at least once a month, unchanged or not.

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
`catalog.json` lists all of Leafen's catalog apps and features those
`catalog-apps/featured.json` names ([Apps](apps.md#distribution)).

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
the new format under its own name (`release-v2.json`, `sponsors-v2.json`)
**and keep publishing the earlier ones**, filled with what earlier servers
understand. Installed servers stay for years; they keep getting update and
security notices, and the sponsors they can show, from the files of their own
format.

The sponsor list and each release's notice are signed when they're published,
with keys kept encrypted off the repository, and every published list stays
public. A release build trusts only the production keys and reads the
official address, both in `internal/app/release_keys_production.go`. A
development build trusts the development keys in the source, which sign test
lists only, and reads lists only from `LEAFEN_RELEASE_LIST_URL`.
