package recorder

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

var ErrS7VolumeFormat = errors.New("not a supported S7 v1.6 recording volume")

// Check a populated candidate read-only, before writeDSN enables WAL or
// migration changes its contents. A renamed legacy database is not accepted.
func preflightS7Volume(path string, allowUninitialized bool) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && allowUninitialized {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrS7VolumeFormat
	}
	if info.Size() == 0 {
		if allowUninitialized {
			return nil
		}
		return ErrS7VolumeFormat
	}
	db, err := sql.Open(driverName, readDSN(path))
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('sessions','packets','s7_packet_details','s7_packet_targets')").Scan(&n); err != nil {
		return errors.Join(ErrS7VolumeFormat, err)
	}
	if n != 4 {
		return fmt.Errorf("%w: expected four protocol tables, found %d", ErrS7VolumeFormat, n)
	}
	return nil
}
