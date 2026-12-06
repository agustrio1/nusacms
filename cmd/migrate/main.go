// Command migrate applies SQL migrations from the migrations/ directory.
//
// Usage:
//
//	migrate up
//	migrate down <N>        roll back N migrations
//	migrate down all        roll back everything
//	migrate goto <N>
//	migrate force <N>       set the version without running SQL (fixes a dirty state)
//	migrate version
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: migrate up | down <N|all> | goto <N> | force <N> | version")
	}
	cmd := args[0]

	// Destructive commands are blocked in production unless explicitly allowed.
	switch cmd {
	case "down", "goto", "force":
		if strings.EqualFold(os.Getenv("APP_ENV"), "production") &&
			os.Getenv("MIGRATE_ALLOW_DESTRUCTIVE") != "yes" {
			return fmt.Errorf("%q is blocked in production; set MIGRATE_ALLOW_DESTRUCTIVE=yes to override", cmd)
		}
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	dsn, err := toPgx5(dbURL)
	if err != nil {
		return err
	}

	path := os.Getenv("MIGRATIONS_PATH")
	if path == "" {
		path = "migrations"
	}

	m, err := migrate.New("file://"+path, dsn)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	defer func() { _, _ = m.Close() }()

	switch cmd {
	case "up":
		return report(m.Up())

	case "down":
		if len(args) != 2 {
			return errors.New("usage: migrate down <N|all>")
		}
		if args[1] == "all" {
			return report(m.Down())
		}
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return errors.New("down: N must be a positive integer or 'all'")
		}
		return report(m.Steps(-n))

	case "goto":
		n, err := parseVersion(args)
		if err != nil {
			return err
		}
		return report(m.Migrate(uint(n)))

	case "force":
		n, err := parseVersion(args)
		if err != nil {
			return err
		}
		return report(m.Force(n))

	case "version":
		v, dirty, err := m.Version()
		if errors.Is(err, migrate.ErrNilVersion) {
			fmt.Println("no migrations applied")
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Printf("version %d (dirty: %t)\n", v, dirty)
		return nil

	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func report(err error) error {
	if errors.Is(err, migrate.ErrNoChange) {
		fmt.Println("no change")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Println("ok")
	return nil
}

func parseVersion(args []string) (int, error) {
	if len(args) != 2 {
		return 0, fmt.Errorf("usage: migrate %s <N>", args[0])
	}
	n, err := strconv.Atoi(args[1])
	if err != nil || n < 0 {
		return 0, errors.New("N must be a non-negative integer")
	}
	return n, nil
}

// toPgx5 converts a postgres:// URL to the pgx5:// scheme used by the
// golang-migrate pgx v5 driver.
func toPgx5(u string) (string, error) {
	for _, p := range []string{"postgres://", "postgresql://"} {
		if strings.HasPrefix(u, p) {
			return "pgx5://" + strings.TrimPrefix(u, p), nil
		}
	}
	return "", errors.New("DATABASE_URL must start with postgres:// or postgresql://")
}
