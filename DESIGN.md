# wikied Design

## Repository Layout

```text
.wikied/
├── wiki.db          # documents and metadata (SQLite)
├── blobs/
│   └── sha256/      # binary files grouped by hash algorithm
│       └── <ab>/    # 2-char prefix subdirectories
└── tmp/             # temp files for atomic writes
```

## Core Model

- Pages are flat, independent units rather than a directory tree. Hierarchies
  such as manuals or guides are built by composing pages together (optionally
  pinned to specific revision hashes), so one page can appear in multiple
  contexts without duplication.
- Each page has its own history, not a snapshot of the whole repo.
- Each page has a fixed `page_id` (UUID v7), while its `slug` can change
  without breaking history.
- Hashes include the algorithm name (for example, `sha256:<hex>`) so the
  hash algorithm can be changed later.
- Each page keeps a hash chain of revisions with full text saved per
  revision (delta storage can be added later without changing hashes).
- `create`, `edit`, `rename`, `delete`, and `restore` are all saved in the
  revision history, so other tables (`pages`, `redirects`, links, search)
  can be rebuilt from it at any time.
- Binary files are saved in a shared `blobs/` folder under `<algo>/<ab>/<hex>`
  by content hash and linked from page text. Unused files can be removed later
  with GC.

## Revision Format

Each revision hash is computed from a fixed plain-text format: 7 header
lines in a fixed order, each ending with a newline. All header keys are
always present. Only two header values can be empty: `parent` on `create`,
and `text` on `delete`.

```text
page <uuid>
parent <rev_hash>
op <create|edit|rename|delete|restore>
slug <name>
text <text_hash>
author <name>
time <utc-rfc3339>
```

## Operation Rules

- Slugs are flat names (no `/` hierarchy), stored as UTF-8 with Unicode NFC
  normalization and lowercased.
- Spaces and consecutive underscores are merged into a single `_`, and
  leading or trailing underscores are trimmed.
- Empty slugs, `/`, `.`, `..`, control characters (including newlines), and
  names starting with `@` are not allowed.
- Authors are non-empty UTF-8 strings with no leading or trailing whitespace
  and no control characters.
- Repository operations expect already-normalized slugs and authors and return
  an invalid slug or author error otherwise. Callers normalize raw user input
  before calling them.
- `edit`, `rename`, `delete`, and `restore` must pass the expected `parent`
  revision hash. If it does not match the latest revision, the operation
  fails with a conflict error.
- `restore` uses the page's last slug by default, or a new slug if given. If
  the target slug is already in use by an active page, it fails with a
  slug-exists error.
- An `edit` with the same text hash (or a `rename` to the same slug) does
  not create a new revision and returns a no-change error.
- Deleted pages remain queryable separately from active pages. Because a
  deleted slug can be reused, looking up deleted pages by slug can return
  multiple pages, distinguished by `page_id`.

## Database Tables

`wiki.db` splits tables into source tables and derived tables. Source tables
keep the original data. Derived tables are for fast lookup and can be
rebuilt from `revisions`.

### Source Tables

- `texts`: `hash` (PK), `body`, `size`
- `revisions`: `seq` (INTEGER PK, auto-increment order for rebuild),
  `rev_hash` (UNIQUE), `page_id`, `parent_hash`, `op`, `slug`, `text_hash`,
  `author`, `created_at` (UNIQUE on `page_id, parent_hash`)
- `blobs`: `hash` (PK), `mime_type`, `size`, `filename`, `author`,
  `created_at`

### Derived Tables

- `pages`: `page_id` (PK), `slug` (UNIQUE where `deleted = 0`), `head_rev`,
  `text_hash`, `deleted`, `updated_at`
- `redirects`: `old_slug` (PK), `page_id`

Link tracking (such as backlinks and page composition) and search indexing
are left out of the core schema for now and will be added later as derived
layers.
