package app

import (
	"os"
	"strings"
	"sync"
)

// The memory the server plans for (2026-10-18: a long run on a 64 GB
// machine grew to 5.2 GB in caches sized for any machine — a 32 MB page
// cache for each of about fifty connections and a 2 GB memory map), in one
// place: what its container allows, else LEAFEN_MEMORY_LIMIT, else half of
// this machine's memory (at least 2 GiB, as the Docker hint gives, at most
// all of it), else 1.5 GiB. SQLite's page cache, memory map and lookaside,
// the data connections, the Go runtime's soft limit and photo previews are
// sized from it: a large machine keeps what it had, a small NAS takes less.
//
// Each connection to the data database holds the whole schema in memory
// once it has run a statement — over three thousand tables, indexes and
// triggers — beside its page cache and the statements it keeps compiled
// (sqlite_statement_cache.go). The plan counts that for every connection it
// lets the data database open (2026-12-13: a server planned for 32 GiB
// held 309–641 MiB in idle connections, 12–13 MiB each with the statements
// they keep; 2026-12-14: the schema alone took 9.6 MiB a connection at
// schema 979). In 1 GiB and 2 GiB containers under 64 readers at once and
// four large imports, the server's own memory stayed under 600 and 760 MiB.

const (
	// Without any other answer, the memory a self-hosted server is given by
	// default.
	serverMemoryDefaultLimit = 1536 * memoryMiB
	// What one connection to the data database holds of its own, whatever
	// it reads: the schema and the statements it keeps compiled.
	sqliteConnectionHeld = 13 * memoryMiB
	// The data database's connections the plan doesn't size: the write
	// connection, the SQL queries' (database_sql_query_connection.go) and a
	// checkpoint's or the replica's own.
	dataDatabaseFixedConnections = 1 + databaseSQLReadConnections + 1
	// The fewest read and read-snapshot connections a small server keeps.
	dataReadConnectionsLeast     = 4
	readSnapshotConnectionsLeast = 2
	// Each data connection's page cache is a share of a quarter of the
	// memory, between these.
	sqlitePageCacheMinKiB = 2 * 1024
	sqlitePageCacheMaxKiB = 32_000
	// SQLite's largest memory map, its first 2 GB (SQLITE_MAX_MMAP_SIZE in
	// the build).
	sqliteMemoryMapMax = 2147418112
)

// serverMemoryLimit is the memory the server plans for and where that came
// from, settled once.
var serverMemoryLimit = sync.OnceValues(func() (int64, string) {
	root := strings.TrimSpace(os.Getenv(cgroupRootEnvironment))
	if root == "" {
		root = defaultCgroupRoot
	}
	if snapshot, err := readMemoryCgroupSnapshot(root); err == nil && snapshot.LimitBytes > 0 {
		return snapshot.LimitBytes, "the container"
	}
	if raw := strings.TrimSpace(os.Getenv(memoryLimitEnvironment)); raw != "" {
		if mebibytes, err := parseMemoryOverrideMiB(raw); err == nil {
			return mebibytes * memoryMiB, memoryLimitEnvironment
		}
	}
	if total, ok := hostMemoryBytes(); ok && total > 0 {
		// Never more than the machine has: a 1 GiB machine planned for its
		// caches and connections as for 2 GiB.
		if planned := max(memoryDefaultLimitFloorMiB*memoryMiB, total/2); planned < total {
			return planned, "half of this machine's memory"
		}
		return total, "this machine's memory"
	}
	return serverMemoryDefaultLimit, "the default"
})

// serverMemoryKnown says whether the limit came from what the server could
// learn rather than the default.
func serverMemoryKnown() bool {
	_, source := serverMemoryLimit()
	return source != "the default"
}

// serverMemoryPlan is what the plan gives, as the doctor command and the
// start show it.
func serverMemoryPlan() map[string]any {
	limit, source := serverMemoryLimit()
	return map[string]any{"limitMiB": limit / memoryMiB, "from": source, "pageCacheKiB": sqlitePageCacheKiB(),
		"memoryMapMiB": sqliteMemoryMap() / memoryMiB, "dataConnections": dataReadConnections(),
		"snapshotConnections": readSnapshotConnections()}
}

// dataReadConnections is how many read connections the data database
// keeps (app.go); readSnapshotConnections the read snapshots'
// (read_snapshot.go).
func dataReadConnections() int {
	reads, _ := plannedDataConnections()
	return reads
}

func readSnapshotConnections() int {
	_, snapshots := plannedDataConnections()
	return snapshots
}

// plannedDataConnections is the reads' and the read snapshots' share of the
// connections a quarter of the memory holds at sqliteConnectionHeld each,
// two to one, each pool at most its full size (more than SQLite here gains
// from, 2026-10-14) and at least a few: from about 2.7 GiB a server keeps
// both full; 2 GiB keeps 23 and 12, 1 GiB 10 and 5.
var plannedDataConnections = sync.OnceValues(func() (int, int) {
	limit, _ := serverMemoryLimit()
	room := int(limit/4/sqliteConnectionHeld) - dataDatabaseFixedConnections
	reads := min(max(room*2/3, dataReadConnectionsLeast), workspaceDataConnections)
	snapshots := min(max(room-reads, readSnapshotConnectionsLeast), readSnapshotPoolSize)
	return reads, snapshots
})

// sqliteConnections is every connection the server may open at once: the
// data's read and write connections, the read snapshots, the SQL queries'
// (database_sql_query_connection.go), PocketBase's log database, and a few
// more (the replica, imports).
func sqliteConnections() int {
	return dataReadConnections() + 1 + readSnapshotConnections() + databaseSQLReadConnections + 20 + 1 + 4
}

// sqlitePageCacheKiB is each data connection's page cache, in KiB.
func sqlitePageCacheKiB() int64 {
	limit, _ := serverMemoryLimit()
	return min(max(limit/4/int64(sqliteConnections())/1024, sqlitePageCacheMinKiB), sqlitePageCacheMaxKiB)
}

// sqliteMemoryMap is the bytes of the data database read through a memory
// map: as much as SQLite maps, whatever the memory (2026-10-18: a quarter of
// the memory left a 3.4 GB database's reads beyond 384 MiB to a read call
// each, 17.5% of the CPU, and widening it halved the reads' p95). The map
// holds no memory of its own: its pages are the system's file cache, the
// same a read call fills, reclaimed the same way, and on the 64-bit systems
// Leafen runs on the address space is plenty. A 2.5 GB backup in a 1 GiB
// container read with it as without it.
func sqliteMemoryMap() int64 {
	return sqliteMemoryMapMax
}

// sendRoomPlanned is what the server's connections may have waiting for
// their readers together (internal/sendroom): a part of the memory a small
// machine's system can spare, and at most a quarter of the gigabyte some
// systems have for all their connections, those of every program.
func sendRoomPlanned() int64 {
	limit, _ := serverMemoryLimit()
	return min(max(limit/32, 32*memoryMiB), 256*memoryMiB)
}
