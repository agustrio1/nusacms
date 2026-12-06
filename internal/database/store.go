package database

import (
	"context"

	"github.com/jackc/pgx/v5"

	"nusacms/internal/database/sqlc"
)

// Store bundles the generated sqlc queries with transaction support.
// Domain repositories (Phase 3 onward) depend on small interfaces and are
// implemented on top of *sqlc.Queries.
type Store struct {
	*sqlc.Queries
	db *DB
}

// NewStore creates a Store backed by the connection pool.
func NewStore(db *DB) *Store {
	return &Store{Queries: sqlc.New(db.Pool()), db: db}
}

// ExecTx runs fn with queries bound to a single transaction. It commits if fn
// returns nil and rolls back otherwise.
func (s *Store) ExecTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	return s.db.InTx(ctx, func(tx pgx.Tx) error {
		return fn(s.Queries.WithTx(tx))
	})
}
