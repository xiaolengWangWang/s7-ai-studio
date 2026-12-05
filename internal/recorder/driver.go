package recorder

import (
    "errors"

    "modernc.org/sqlite"
    sqlite3 "modernc.org/sqlite/lib"
)

const driverName = "sqlite"

func init() {
    // _pragma DSN values are SQL text; reject values containing multiple statements.
    sqlite.StrictPragmas(true)
}

func writeDSN(path string) string {
    return fileURI(path) + "?_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-16000)"
}

func readDSN(path string) string {
    return fileURI(path) + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-8000)&_pragma=query_only(ON)"
}

func snapshotDSN(path string) string {
    return fileURI(path) + "?mode=ro&_pragma=busy_timeout(5000)"
}

func isFull(err error) bool {
    var e *sqlite.Error
    return errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_FULL
}

func isBusy(err error) bool {
    var e *sqlite.Error
    if !errors.As(err, &e) { return false }
    code := e.Code() & 0xff
    return code == sqlite3.SQLITE_BUSY || code == sqlite3.SQLITE_LOCKED
}
