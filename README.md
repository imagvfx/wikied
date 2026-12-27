# wikied

`wikied` is a version control program and web server for wikis.

## Package Layout

The repository root is the core Go library (`package wikied`). The CLI lives
under `cmd/wikied` and the web server lives under `web`. Both use this library.
