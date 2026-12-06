// Command createadmin membuat akun Super Admin pertama.
// Pemakaian: DATABASE_URL=... go run ./cmd/createadmin -email a@b.id -username admin -name "Admin"
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"nusacms/internal/database/sqlc"
	"nusacms/internal/security"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9_.-]{3,40}$`)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	email := flag.String("email", "", "email Super Admin")
	username := flag.String("username", "", "username (a-z 0-9 _ . -, 3-40 karakter)")
	name := flag.String("name", "", "nama tampilan (default: username)")
	flag.Parse()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL belum diatur")
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(*email))
	if err != nil {
		return errors.New("email tidak valid")
	}
	uname := strings.ToLower(strings.TrimSpace(*username))
	if !usernameRe.MatchString(uname) {
		return errors.New("username tidak valid")
	}
	display := strings.TrimSpace(*name)
	if display == "" {
		display = uname
	}

	pw, err := readPassword("Password: ")
	if err != nil {
		return err
	}
	pw2, err := readPassword("Ulangi password: ")
	if err != nil {
		return err
	}
	if pw != pw2 {
		return errors.New("password tidak sama")
	}
	if err := security.ValidatePassword(pw); err != nil {
		return err
	}

	hasher, err := security.NewPasswordHasher(security.DefaultPasswordParams())
	if err != nil {
		return err
	}
	hash, err := hasher.Hash(pw)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("koneksi database: %w", err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)
	user, err := q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:           strings.ToLower(addr.Address),
		Username:        uname,
		DisplayName:     display,
		PasswordHash:    hash,
		Status:          "active",
		EmailVerifiedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("membuat user: %w", err)
	}
	role, err := q.GetRoleBySlug(ctx, "super-admin")
	if err != nil {
		return fmt.Errorf("mengambil role super-admin: %w", err)
	}
	if err := q.AssignRoleToUser(ctx, sqlc.AssignRoleToUserParams{UserID: user.ID, RoleID: role.ID}); err != nil {
		return fmt.Errorf("memberi role: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	fmt.Printf("Super Admin dibuat: %s (%s)\n", uname, addr.Address)
	return nil
}

func readPassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("stdin harus terminal interaktif")
	}
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(b), err
}
