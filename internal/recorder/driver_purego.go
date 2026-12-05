package recorder

import (
	"errors"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// All platforms use the same pure-Go SQLite implementation. This removes
// CGO build-tag divergence and keeps database behavior identical on Windows,
// macOS, Linux, ARM64 and cross-compiled targets.
const driverName = "sqlite"

// writeDSN configures every pooled connection through the driver's DSN pragma
// mechanism. Never interpolate caller-controlled values into this string.
func writeDSN(path string) string {
	return fileURI(path) + "?_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)"
}

// readDSN opens a strictly read-only connection and applies query_only to each
// connection created by database/sql, not merely the first pooled connection.
func readDSN(path string) string {
	return fileURI(path) + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(ON)&_pragma=temp_store(MEMORY)"
}

// isFull reports SQLite's database/page limit error.
func isFull(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_FULL
}
