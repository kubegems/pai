package migrations

import (
	"embed"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed *.sql
var fs embed.FS

func RunMigrations(dbtype, dsn string) error {
	driver, err := iofs.New(fs, ".")
	if err != nil {
		return err
	}
	fullDatabaseURL := dbtype + "://" + dsn
	m, err := migrate.NewWithSourceInstance("iofs", driver, fullDatabaseURL)
	if err != nil {
		return err
	}
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return err
	}
	return nil
}
