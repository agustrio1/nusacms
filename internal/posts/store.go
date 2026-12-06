package posts

import (
	"context"
	"time"
)

// Store adalah akses data artikel (diimplementasikan PGStore).
type Store interface {
	Get(ctx context.Context, id string) (*Post, error) // termasuk sampah
	SlugTaken(ctx context.Context, slug, exceptID string) (bool, error)
	List(ctx context.Context, p ListParams) ([]Post, int64, error)
	StatusCounts(ctx context.Context, authorID string) (map[Status]int64, error)
	Terms(ctx context.Context, postIDs []string) (map[string]Terms, error)

	Create(ctx context.Context, rec Record) (string, error)
	Update(ctx context.Context, id string, rec Record) error
	SetStatus(ctx context.Context, id string, ch StatusChange) error
	PublishDue(ctx context.Context, now time.Time) (int64, error)
	Delete(ctx context.Context, id string) error // hanya yang di sampah

	ListRevisions(ctx context.Context, postID string, limit int) ([]Revision, error)
	GetRevision(ctx context.Context, postID string, number int) (*Revision, error)
	SaveAutosave(ctx context.Context, postID string, rev RevisionRecord) error
}
