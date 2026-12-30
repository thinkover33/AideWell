# Preserved report artifacts

An accepted report is not, by itself, a copy of its files. Select **Preserve
reported worker-owned local files on acceptance** in review, or include
`preserve_local_artifacts: true` on the coordinator's accept tool. This is an
explicit opt-in: old reports and external references are not silently copied.

The first implementation handles small generated evidence (notes, tables,
plots, logs and code). A report lists relative file paths under the worker's
own scratch root or a single verified independent repository checkout.
The application rejects traversal, absolute paths, streams and linked paths;
a local project's `source` and the shared `context` are never copy roots.
External references (URLs, Git references) remain references, not verified
copies. Preserve large datasets or model weights externally for now.

- Up to 20 files, at most 5 MiB each and 20 MiB total per accepted report.
- Read using pinned no-follow directories and require regular files. A local
  scratch project's configured home and ownership marker determine its root;
  the worker cannot supply a different root. Repository preservation requires
  a single independent owned checkout. Multiple checkouts need explicit
  path-identity support later.
- Store the chosen bytes, SHA256, size, opaque artifact ID, original relative
  path and display name in the SQLite task database. The capture and acceptance
  transaction publish all records together, or none. Missing, unsafe or
  oversized files leave the report reviewable, so the coordinator can request
  a corrected submission. The operation records bytes at acceptance time;
  it does not attest that they are the bytes at report submission.
- A later accepted revision with the same display name receives a distinct
  identity and cannot overwrite the older bytes. The history and report
  detail UI expose each version's preserved files and downloads. The scoped
  download validates hash and size and serves an attachment rather than
  executable inline content. Original filenames are display metadata, not
  storage paths.
- SQLite backup now covers these bounded snapshots alongside accepted reports
  and memory. Explicit deletion of the project removes its database-owned snapshots, just as it removes the accepted report records; retaining the separate context directory is not a snapshot export. Backup still excludes shared context and external folders. Larger
  immutable blobs, portable export and explicit quotas for total project
  storage remain future work.

A preserved file is independent of worker workspace cleanup. This does not
enable automatic archive of scratch or linked-folder workers: other owned
output and cleanup safety still need a dedicated guard. Existing repository
auto-archive preflight retains its conservative checks and legacy artifact
retention behavior. An explicit small snapshot is additional evidence, not
permission to delete unlisted files or discard Git changes.
