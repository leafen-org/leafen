# Leafen Litestream fork

This directory is Leafen's modified copy of
`github.com/benbjohnson/litestream@v0.5.20`: the library, without its command,
the storage clients Leafen doesn't use, its VFS, its documents and its tests.
Leafen carries it because upstream holds SQLite's write lock while it does
long work, and nobody's write goes through meanwhile:

- for as long as it takes to read, compress and sync the whole database, each
  time it takes the whole database as the next file of a replica: as a replica
  starts, where the write-ahead log was started over while nothing looked, and
  after a log grown past its limit was emptied. Measured on an M1 Max, seven to
  ten seconds for half a gigabyte, half a minute for two;
- for as long as a checkpoint takes to copy the log into the database file: up
  to four seconds after an import of 900 MB.

The intentional delta:

- `beside_writers.go`, a file of Leafen's: the write lock is held only while the
  snapshot's boundary is fixed. The long-running read transaction is begun again
  at the boundary, and keeps the pages up to it as they are while others write.
  The file says what that rests on, and when the lock is held throughout, as
  upstream does. A snapshot whose read transaction didn't stand until its last
  page is thrown away. And most of a long log is copied into the database file
  before a checkpoint takes the lock for the rest.
- `log_state.go`, a file of Leafen's: how much of the write-ahead log is in no
  file of the replica's yet. Upstream says only which files have gone, so a large
  change being put together, or one no file can be made of on a full disk,
  counted as nothing waiting.
- `l0_writer.go`, a file of Leafen's: the next file is written through a buffer.
- `stage_again.go`, a file of Leafen's: after a file couldn't be made, for a full
  disk or a folder that takes none, the monitor tries again within seconds of the
  cause being gone, and `StageError` says why no file can be made meanwhile.
  Upstream waits up to five minutes and says so in its log alone.
- `db.go`, in `sync` and `checkpointWithExecutor`: the calls into the first file,
  and the buffer; in `monitor`, that wait.
  `leafen.patch` is the whole difference.

The format of what is written doesn't change: a replica written by upstream
v0.5.20 is gone on with, and the other way round.

To see the difference from the pinned upstream without touching this copy, run
from `product/`:

```sh
tmp_root="$(mktemp -d)"
trap 'rm -rf "$tmp_root"' EXIT
GOMODCACHE="$tmp_root/mod" go mod download github.com/benbjohnson/litestream@v0.5.20
diff -ru "$tmp_root/mod/github.com/benbjohnson/litestream@v0.5.20" \
  third_party/litestream | grep -v '^Only in .*/mod/'
```

A new upstream version is taken by copying the same files of it here, applying
`leafen.patch`, and running upstream's own tests on a copy of the whole module
with these files put in. Look first whether upstream still holds the lock:
if it doesn't, this copy goes.

The upstream Apache License 2.0 is retained as `LICENSE`.
