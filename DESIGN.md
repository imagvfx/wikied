# wikied Design

## Repository Layout

```text
.wikied/
├── wiki.db          # documents and metadata (SQLite)
├── blobs/
│   └── sha256/      # binary files grouped by hash algorithm
└── tmp/             # temp files for atomic writes
```

## Core Model

- Each page has its own history, not a snapshot of the whole repo.
- Each page has a fixed `page_id` (UUID v7), while its path (`slug`) can
  change without breaking history.
- Hashes include the algorithm name (for example, `sha256:<hex>`) so the
  hash algorithm can be changed later.
- Each page keeps a hash chain of revisions with full text saved per
  revision (delta storage can be added later without changing hashes).
- `create`, `edit`, `rename`, `delete`, and `restore` are all saved in the
  revision history, so other tables (`pages`, `redirects`, search) can be
  rebuilt from it at any time.
- Binary files are saved in a shared `blobs/` folder by hash and linked from
  page text. Unused files can be removed later with GC.

## Revision Format

Each revision hash is computed from a fixed plain-text format: 7 header
lines in a fixed order, a blank line, and an optional message body. All
header keys are always present. Only two header values can be empty:
`parent` on `create`, and `text` on `delete`.

```text
page <uuid>
parent <rev_hash>
op <create|edit|rename|delete|restore>
slug <path>
text <text_hash>
author <name>
time <utc-rfc3339>

<optional message>
```

## Operation Rules

- Slugs are stored as UTF-8 with Unicode NFC normalization and lowercased.
- Leading, trailing, and duplicate slashes are removed. Spaces and
  consecutive underscores are merged into a single `_`.
- Empty slugs, `.`, `..`, control characters (including newlines), and paths
  starting with `@` are not allowed.
- `edit`, `rename`, `delete`, and `restore` must pass the expected `parent`
  revision hash. If it does not match the latest revision, the operation
  fails with a conflict error.
- `restore` uses the page's last slug by default, or a new slug if given. If
  the target slug is already in use by an active page, it fails with a
  slug-exists error.
- An `edit` with the same text hash (or a `rename` to the same slug) does
  not create a new revision and returns a no-change error.

## Database Tables

`wiki.db` splits tables into source tables and derived tables. Source tables
keep the original data. Derived tables are for fast lookup and can be
rebuilt from `revisions`.

### Source Tables

- `texts`: `hash` (PK), `body`, `size`
- `revisions`: `seq` (INTEGER PK, auto-increment order for rebuild),
  `rev_hash` (UNIQUE), `page_id`, `parent_hash`, `op`, `slug`, `text_hash`,
  `author`, `created_at`, `message` (UNIQUE on `page_id, parent_hash`)
- `blobs`: `hash` (PK), `mime_type`, `size`, `filename`, `author`,
  `created_at`

### Derived Tables

- `pages`: `page_id` (PK), `slug` (UNIQUE where `deleted = 0`), `head_rev`,
  `text_hash`, `deleted`, `updated_at`
- `redirects`: `old_slug` (PK), `page_id`

Search indexing is left out of the core schema for now and will be added
later as a derived layer.
