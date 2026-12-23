package storage

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/stonith404/umpteenth/backend/internal/database"
)

type databaseStorage struct {
	db *database.DB
}

// NewDatabaseStorage stores blobs in the blobs table, which works for HA without extra infrastructure
func NewDatabaseStorage(db *database.DB) FileStorage {
	return &databaseStorage{db: db}
}

func (s *databaseStorage) Save(ctx context.Context, key string, data io.Reader) error {
	buf, err := io.ReadAll(data)
	if err != nil {
		return fmt.Errorf("failed to read blob: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO blobs (key, data, size, updated_at) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (key) DO UPDATE SET data = excluded.data, size = excluded.size, updated_at = excluded.updated_at`,
		cleanKey(key), buf, int64(len(buf)), database.Now())
	if err != nil {
		return fmt.Errorf("failed to save blob: %w", err)
	}
	return nil
}

func (s *databaseStorage) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	r := &blobReader{ctx: ctx, db: s.db, key: cleanKey(key)}
	err := s.db.QueryRowContext(ctx, "SELECT size FROM blobs WHERE key = $1", r.key).Scan(&r.size)
	if database.IsNotFound(err) {
		return nil, 0, ErrNotExist
	} else if err != nil {
		return nil, 0, fmt.Errorf("failed to load blob: %w", err)
	}
	return io.NopCloser(r), r.size, nil
}

// blobChunk is how much of a blob its reader holds in memory
const blobChunk = 1 << 20

// blobReader loads a blob piece by piece, since someone who downloads slowly would otherwise keep all of it in memory for as long as they like
type blobReader struct {
	ctx          context.Context
	db           *database.DB
	key          string
	offset, size int64
	chunk        []byte
}

func (r *blobReader) Read(p []byte) (int, error) {
	if len(r.chunk) == 0 {
		if r.offset == r.size {
			return 0, io.EOF
		}
		// Nothing past the announced size is read, since the blob may have been replaced by a longer one meanwhile
		err := r.db.QueryRowContext(r.ctx, "SELECT substr(data, CAST($2 AS INTEGER), CAST($3 AS INTEGER)) FROM blobs WHERE key = $1", r.key, r.offset+1, min(blobChunk, r.size-r.offset)).Scan(&r.chunk)
		if err != nil {
			return 0, fmt.Errorf("failed to read blob: %w", err)
		}
		// The blob was replaced by a shorter one meanwhile
		if len(r.chunk) == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		r.offset += int64(len(r.chunk))
	}
	n := copy(p, r.chunk)
	r.chunk = r.chunk[n:]
	return n, nil
}

func (s *databaseStorage) DeleteAll(ctx context.Context, prefix string) error {
	cond, args := s.prefixCondition(prefix)
	_, err := s.db.ExecContext(ctx, "DELETE FROM blobs WHERE "+cond, args...)
	if err != nil {
		return fmt.Errorf("failed to delete blobs: %w", err)
	}
	return nil
}

func (s *databaseStorage) List(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	cond, args := s.prefixCondition(prefix)
	rows, err := s.db.QueryContext(ctx, "SELECT key, size FROM blobs WHERE "+cond+" ORDER BY key", args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list blobs: %w", err)
	}
	defer rows.Close()

	var out []ObjectInfo
	for rows.Next() {
		var info ObjectInfo
		err = rows.Scan(&info.Key, &info.Size)
		if err != nil {
			return nil, fmt.Errorf("failed to scan blob: %w", err)
		}
		out = append(out, info)
	}
	return out, rows.Err()
}

func (s *databaseStorage) Close() error { return nil }

// prefixCondition returns a condition on key matching every blob below the directory-like prefix, and its arguments
// SQLite compares text bytewise, so a key range there walks the primary key index instead of running LIKE over every blob
// Postgres compares text in the database collation, where a key range is not the same as a byte prefix, so it keeps the escaped LIKE
func (s *databaseStorage) prefixCondition(prefix string) (string, []any) {
	prefix = dirPrefix(prefix)
	if s.db.Engine() != database.EngineSQLite {
		return `key LIKE $1 ESCAPE '\'`, []any{likePrefix(prefix)}
	}
	upper, ok := prefixUpperBound(prefix)
	if !ok {
		return "key >= $1", []any{prefix}
	}
	return "key >= $1 AND key < $2", []any{prefix, upper}
}

// prefixUpperBound returns the smallest string that sorts bytewise after every string starting with prefix
// It reports false when no such string exists, which happens for an empty prefix or one made only of 0xFF bytes
func prefixUpperBound(prefix string) (string, bool) {
	b := []byte(prefix)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 0xFF {
			b[i]++
			return string(b[:i+1]), true
		}
	}
	return "", false
}

func likePrefix(prefix string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix) + "%"
}
