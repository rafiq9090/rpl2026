package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001_init.sql
var initSQL string

// Pools holds strictly separated writer (1 conn) and reader (N conns) SQLite pools.
type Pools struct {
	Writer *sql.DB
	Reader *sql.DB
}

var walPragmas = []string{
	"PRAGMA journal_mode = WAL;",
	"PRAGMA synchronous = NORMAL;",
	"PRAGMA busy_timeout = 5000;",
	"PRAGMA foreign_keys = ON;",
	"PRAGMA temp_store = MEMORY;",
	"PRAGMA cache_size = -16000;",
	"PRAGMA mmap_size = 67108864;",
	"PRAGMA wal_autocheckpoint = 1000;",
}

// Open initializes the SQLite WAL database, applies pragmas, runs migrations, and returns split pools.
func Open(dbPath string) (*Pools, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("abs db path: %w", err)
	}

	writerDSN := fmt.Sprintf("file:%s?_txlock=immediate", filepath.ToSlash(absPath))
	writer, err := sql.Open("sqlite", writerDSN)
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	writer.SetConnMaxLifetime(0)

	for _, p := range walPragmas {
		if _, err := writer.Exec(p); err != nil {
			_ = writer.Close()
			return nil, fmt.Errorf("writer pragma %q: %w", p, err)
		}
	}

	var journalMode string
	if err := writer.QueryRow("PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("verify journal_mode: %w", err)
	}
	if journalMode != "wal" {
		_ = writer.Close()
		return nil, fmt.Errorf("expected journal_mode=wal, got %q", journalMode)
	}

	if _, err := writer.Exec(initSQL); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("run init migration: %w", err)
	}

	// Safe incremental column migrations for existing DBs
	_, _ = writer.Exec(`ALTER TABLE sponsors ADD COLUMN media_type TEXT NOT NULL DEFAULT 'IMAGE';`)
	_, _ = writer.Exec(`ALTER TABLE sponsors ADD COLUMN poster_url TEXT NOT NULL DEFAULT '';`)
	_, _ = writer.Exec(`ALTER TABLE teams ADD COLUMN banner_url TEXT NOT NULL DEFAULT '';`)

	readerDSN := fmt.Sprintf("file:%s?mode=ro", filepath.ToSlash(absPath))
	reader, err := sql.Open("sqlite", readerDSN)
	if err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("open reader: %w", err)
	}
	readConns := runtime.NumCPU()
	if readConns < 4 {
		readConns = 4
	}
	reader.SetMaxOpenConns(readConns)
	reader.SetMaxIdleConns(readConns)

	for _, p := range []string{
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA query_only = ON;",
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA cache_size = -16000;",
		"PRAGMA mmap_size = 67108864;",
	} {
		if _, err := reader.Exec(p); err != nil {
			_ = reader.Close()
			_ = writer.Close()
			return nil, fmt.Errorf("reader pragma %q: %w", p, err)
		}
	}

	return &Pools{Writer: writer, Reader: reader}, nil
}

// BeginImmediate starts a write transaction on the single-connection Writer pool.
func (p *Pools) BeginImmediate(ctx context.Context) (*sql.Tx, error) {
	return p.Writer.BeginTx(ctx, nil)
}

// Close checkpoints the WAL and closes both connection pools cleanly.
func (p *Pools) Close() error {
	if p == nil {
		return nil
	}
	var firstErr error
	if p.Reader != nil {
		if err := p.Reader.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if p.Writer != nil {
		_, _ = p.Writer.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
		if err := p.Writer.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
