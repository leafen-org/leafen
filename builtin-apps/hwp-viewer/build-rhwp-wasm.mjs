#!/usr/bin/env node
// Builds rhwp's WebAssembly (pkg/: rhwp.js, rhwp_bg.wasm and their types)
// from a checkout of its source at a release tag, as rhwp's own release
// builds @rhwp/core (`wasm-pack build --target web --release`, its
// npm-publish workflow), with the crates its Cargo.lock pins raised to the
// releases named below where a pinned one has a known vulnerability, and the
// few changes to rhwp's source a raised release needs. The glue
// it writes must be @rhwp/core's as published, so the published glue (the
// reader's rhwp.js and the studio's bundle) still goes with the module. The
// source paths Rust keeps for its panic messages name /cargo and /build
// instead of this computer's folders. build-rhwp.mjs runs it.
//
// Needs cargo with the wasm32-unknown-unknown target, and wasm-pack,
// wasm-bindgen (the version the lockfile names) and wasm-opt on PATH; it
// downloads none of them. The tag's rust-toolchain.toml names the Rust
// release unless RUSTUP_TOOLCHAIN names another.
//
//	node builtin-apps/hwp-viewer/build-rhwp-wasm.mjs <rhwp source> [<@rhwp/core's rhwp.js>]
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

// The crates raised above the tag's lockfile, each to a release that fixes
// what the pinned one has: serde_json 1.0.151 has RUSTSEC-2026-0649,
// RUSTSEC-2026-0650 (a stack overflow parsing untrusted JSON) and
// RUSTSEC-2026-0659, fixed in 1.0.157; zip 8.6.0 has eight about extracting
// to files, AES entries and the legacy decoders (RUSTSEC-2026-0367 to -0369,
// -0429 and -0545 to -0548), the last fixed in 9.0.5, and 9.8.2 is the one
// GridCraft's module is built on.
export const raised = [['serde_json', '1.0.157'], ['zip', '9.8.2']]

// zip 9 is a new major release: rhwp's manifests ask for 8.5 or a later 8,
// and an entry's name (name(), file_names()) comes back as a result, as zip 9
// no longer decodes it up front. These change each such line of the tag's
// source, every place it appears in its file. zip 9 decodes a name as UTF-8
// and else as CP437, which can't fail, so each reads the names it read on 8.
const sourceChanges = [
  ['Cargo.toml', 'zip = { version = "8.5",', 'zip = { version = "9.0.5",'],
  ['crates/rhwp-password-crypto/Cargo.toml', 'zip = { version = "8.5",', 'zip = { version = "9.0.5",'],
  ['crates/rhwp-password-crypto/src/lib.rs', 'let name = input.name().to_string();',
    'let name = input.name().map_err(|error| PasswordCryptoError::HwpxZip(error.to_string()))?.into_owned();'],
  ['src/parser/mod.rs', 'let name = file.name().to_string();\n        if name.starts_with("Preview/PrvImage") {',
    'let name = file.name().ok()?.into_owned();\n        if name.starts_with("Preview/PrvImage") {'],
  ['src/parser/hwpx/reader.rs', 'self.archive.file_names().map(|s| s.to_string()).collect()',
    'self.archive.file_names().filter_map(|name| name.ok().map(|name| name.into_owned())).collect()'],
  ['src/serializer/hwpx/package_check.rs', 'archive.file_names().map(String::from).collect()',
    'archive.file_names().filter_map(|name| name.ok().map(|name| name.into_owned())).collect()'],
  ['src/serializer/hwpx/package_check.rs', 'if first.name() != "mimetype" {', 'if first.name().ok().as_deref() != Some("mimetype") {'],
  ['src/serializer/hwpx/package_check.rs', '                    first.name()\n', '                    first.name().unwrap_or_default()\n'],
  ['src/diagnostics/hwp5_contract_analyze.rs', 'let name = file.name().to_string();',
    'let name = file.name().map_err(|error| format!("HWPX entry 열기 실패: {error}"))?.into_owned();'],
]

// Replaces each piece of a source file, stopping when it isn't there (the
// tag's source changed: carry the change over by hand).
function change(file, from, to) {
  const text = readFileSync(file, 'utf8')
  if (!text.includes(from)) {
    if (text.includes(to)) return
    throw new Error(`${file} no longer holds ${JSON.stringify(from)}: carry the change over by hand`)
  }
  writeFileSync(file, text.split(from).join(to))
}

export function buildWasm(source, publishedGlue) {
  const root = resolve(source)
  const cargoHome = resolve(process.env.CARGO_HOME || join(homedir(), '.cargo'))
  const flags = [...(process.env.RUSTFLAGS ?? '').split(/\s+/u).filter(Boolean),
    `--remap-path-prefix=${root}=/build/rhwp`, `--remap-path-prefix=${cargoHome}=/cargo`]
  const env = { ...process.env, CARGO_INCREMENTAL: '0', CARGO_ENCODED_RUSTFLAGS: flags.join('\x1f') }
  const run = (command, args) => execFileSync(command, args, { cwd: root, stdio: 'inherit', env })
  for (const [file, from, to] of sourceChanges) change(join(root, file), from, to)
  for (const [crate, version] of raised) run('cargo', ['update', '--package', crate, '--precise', version])
  run('wasm-pack', ['build', '--target', 'web', '--release', '--mode', 'no-install'])
  const built = readFileSync(join(root, 'pkg/rhwp.js'))
  if (publishedGlue && !built.equals(readFileSync(publishedGlue))) {
    throw new Error(`${join(root, 'pkg/rhwp.js')} isn't ${publishedGlue}: the module needs its own glue, carry it over by hand`)
  }
  const module = readFileSync(join(root, 'pkg/rhwp_bg.wasm')).toString('latin1')
  for (const [crate, version] of raised) {
    if (!module.includes(`/${crate}-${version}/`)) throw new Error(`pkg/rhwp_bg.wasm doesn't name ${crate} ${version}`)
  }
  for (const folder of [cargoHome, root, homedir()].filter((path) => path.length > 1)) {
    if (module.includes(folder)) throw new Error(`pkg/rhwp_bg.wasm names ${folder}`)
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  if (!process.argv[2]) throw new Error('Name the rhwp source.')
  buildWasm(process.argv[2], process.argv[3])
}
