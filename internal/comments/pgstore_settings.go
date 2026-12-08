package comments

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/jackc/pgx/v5"
)

var _ SettingsStore = (*PGStore)(nil)

// LoadSettings membaca kunci discussion.* dari tabel settings.
func (s *PGStore) LoadSettings(ctx context.Context) (Settings, error) {
	out := DefaultSettings()
	rows, err := s.db.Query(ctx, `SELECT key, value #>> '{}' FROM settings WHERE key LIKE 'discussion.%'`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var val *string
		if err := rows.Scan(&key, &val); err != nil {
			return out, err
		}
		if val == nil {
			continue
		}
		switch key {
		case "discussion.allow_guests":
			if b, err := strconv.ParseBool(*val); err == nil {
				out.AllowGuests = b
			}
		case "discussion.approval":
			if *val == ApprovalManual || *val == ApprovalPrevious {
				out.Approval = *val
			}
		case "discussion.max_depth":
			if n, err := strconv.Atoi(*val); err == nil && n >= 0 && n <= AbsoluteMaxDepth {
				out.MaxDepth = n
			}
		case "discussion.notify_author":
			if b, err := strconv.ParseBool(*val); err == nil {
				out.NotifyAuthor = b
			}
		}
	}
	return out, rows.Err()
}

// SaveSettings menulis semua kunci dalam satu transaksi.
func (s *PGStore) SaveSettings(ctx context.Context, set Settings) error {
	pairs := []struct {
		key string
		val any
	}{
		{"discussion.allow_guests", set.AllowGuests},
		{"discussion.approval", set.Approval},
		{"discussion.max_depth", set.MaxDepth},
		{"discussion.notify_author", set.NotifyAuthor},
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		for _, p := range pairs {
			raw, err := json.Marshal(p.val)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO settings (key, value) VALUES ($1, $2::jsonb)
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
				p.key, string(raw)); err != nil {
				return err
			}
		}
		return nil
	})
}
