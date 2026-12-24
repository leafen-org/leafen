package platform

import (
	"sync"
	"unsafe"

	"leafen.org/leafen/internal/tryapps"
	"modernc.org/libc"
	sqlitelib "modernc.org/sqlite/lib"
)

// What an app's SQL calls the time — datetime('now'), CURRENT_TIMESTAMP, a
// column's default — is the apps' clock (now.go) as well: on a server started
// to try apps their files are opened by SQLite's own way to files with another
// clock in it. Every other server's go by SQLite's own.

const sqlClockName = "leafen-apps-clock"

var sqlClockMade sync.Once

// sqlClock is what an app's file is opened with besides, "" but on a server
// started to try apps.
func sqlClock() string {
	if tryapps.Here() == nil {
		return ""
	}
	sqlClockMade.Do(func() {
		tls := libc.NewTLS()
		defer tls.Close()
		standing := sqlitelib.Xsqlite3_vfs_find(tls, 0)
		size := unsafe.Sizeof(sqlitelib.Tsqlite3_vfs{})
		// Never let go of: SQLite has it for as long as the program runs.
		made := libc.Xmalloc(tls, libc.Tsize_t(size))
		name, err := libc.CString(sqlClockName)
		if standing == 0 || made == 0 || err != nil {
			panic("SQLite has no way to files to put a clock in")
		}
		files := (*sqlitelib.Tsqlite3_vfs)(memoryAt(made))
		*files = *(*sqlitelib.Tsqlite3_vfs)(memoryAt(standing))
		files.FpNext, files.FzName = 0, name
		files.FxCurrentTime, files.FxCurrentTimeInt64 = functionAt(sqlDays), functionAt(sqlTime)
		if sqlitelib.Xsqlite3_vfs_register(tls, made, 0) != sqlitelib.SQLITE_OK {
			panic("SQLite didn't take the apps' clock")
		}
	})
	return "&vfs=" + sqlClockName
}

// julianEpoch is 1970 as SQLite counts time: in milliseconds from noon in
// Greenwich on 24 November 4714 BC.
const julianEpoch = 210_866_760_000_000

// sqlTime tells SQLite the time, in milliseconds as it counts them.
func sqlTime(_ *libc.TLS, _, into uintptr) int32 {
	*(*int64)(memoryAt(into)) = julianEpoch + appNow().UnixMilli()
	return sqlitelib.SQLITE_OK
}

// sqlDays tells it in days, as SQLite asked before it counted milliseconds.
func sqlDays(_ *libc.TLS, _, into uintptr) int32 {
	*(*float64)(memoryAt(into)) = float64(julianEpoch+appNow().UnixMilli()) / 86_400_000
	return sqlitelib.SQLITE_OK
}

// memoryAt is SQLite's own memory at an address, which Go's collector neither moves nor has.
func memoryAt(address uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&address)) }

// functionAt is a function as SQLite, which was made Go of its C, keeps one:
// the address of what an interface that holds it points at.
func functionAt(function any) uintptr { return (*[2]uintptr)(unsafe.Pointer(&function))[1] }
