package wikied

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrExists       = errors.New("already exists")
	ErrInvalid      = errors.New("invalid")
	ErrRepoExists   = fmt.Errorf("repository %w", ErrExists)
	ErrRepoNotFound = fmt.Errorf("repository %w", ErrNotFound)
)

func wrapErr(err error, target string) error {
	if target == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, target)
}

type Repo struct {
	root string
	db   *sql.DB
}

// Init creates a new .wikied repository under dir and opens it.
// It creates the directory layout and initializes the database tables.
// It returns ErrRepoExists if .wikied already exists under dir.
func Init(dir string) (r *Repo, err error) {
	root := filepath.Join(dir, ".wikied")
	err = os.Mkdir(root, 0755)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("%w: %s", ErrRepoExists, root)
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(root))
		}
	}()
	for _, sub := range []string{
		filepath.Join(root, "blobs", defaultDigestAlgo),
		filepath.Join(root, "tmp"),
	} {
		err = os.MkdirAll(sub, 0755)
		if err != nil {
			return nil, err
		}
	}
	r, err = openRepo(root)
	if err != nil {
		return nil, err
	}
	_, err = r.db.Exec(schemaSQL)
	if err != nil {
		return nil, errors.Join(err, r.Close())
	}
	return r, nil
}

// Open opens an existing .wikied repository under dir.
// It enables WAL mode, foreign keys, busy timeout, and immediate transactions.
// It returns ErrRepoNotFound if .wikied/wiki.db does not exist.
func Open(dir string) (*Repo, error) {
	root := filepath.Join(dir, ".wikied")
	_, err := os.Stat(filepath.Join(root, "wiki.db"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrRepoNotFound, root)
	}
	if err != nil {
		return nil, err
	}
	return openRepo(root)
}

func openRepo(root string) (*Repo, error) {
	dbPath := filepath.Join(root, "wiki.db")
	dsn := fmt.Sprintf(
		"file:%s?_journal_mode=WAL&_busy_timeout=15000&_foreign_keys=on&_txlock=immediate",
		dbPath,
	)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	err = db.Ping()
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Repo{root: root, db: db}, nil
}

// Close closes the repository database connection.
func (r *Repo) Close() error {
	return r.db.Close()
}

const schemaSQL = `
CREATE TABLE texts (
	hash TEXT PRIMARY KEY,
	body TEXT NOT NULL,
	size INTEGER NOT NULL
);

CREATE TABLE revisions (
	seq         INTEGER PRIMARY KEY,
	rev_hash    TEXT NOT NULL UNIQUE,
	page_id     TEXT NOT NULL,
	parent_hash TEXT NOT NULL,
	op          TEXT NOT NULL,
	slug        TEXT NOT NULL,
	text_hash   TEXT NOT NULL,
	author      TEXT NOT NULL,
	created_at  TEXT NOT NULL,
	UNIQUE(page_id, parent_hash)
);

CREATE INDEX idx_revisions_page ON revisions(page_id, seq);

CREATE TABLE blobs (
	hash       TEXT PRIMARY KEY,
	mime_type  TEXT NOT NULL,
	size       INTEGER NOT NULL,
	filename   TEXT NOT NULL,
	author     TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE pages (
	page_id    TEXT PRIMARY KEY,
	slug       TEXT NOT NULL,
	head_rev   TEXT NOT NULL,
	text_hash  TEXT NOT NULL,
	deleted    INTEGER NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX idx_pages_active_slug ON pages(slug) WHERE deleted = 0;

CREATE TABLE redirects (
	old_slug TEXT PRIMARY KEY,
	page_id  TEXT NOT NULL
);
`
