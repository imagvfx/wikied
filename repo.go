package wikied

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

var ErrAlreadyExists = errors.New("wikied: repository already exists")

type Repo struct {
	db *sql.DB
}

func Init(dir string) (r *Repo, err error) {
	root := filepath.Join(dir, ".wikied")
	err = os.Mkdir(root, 0755)
	if errors.Is(err, os.ErrExist) {
		return nil, ErrAlreadyExists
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
		filepath.Join(root, "blobs", "sha256"),
		filepath.Join(root, "tmp"),
	} {
		err = os.MkdirAll(sub, 0755)
		if err != nil {
			return nil, err
		}
	}
	return Open(dir)
}

func Open(dir string) (*Repo, error) {
	dbPath := filepath.Join(dir, ".wikied", "wiki.db")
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
	return &Repo{db: db}, nil
}

func (r *Repo) Close() error {
	return r.db.Close()
}
