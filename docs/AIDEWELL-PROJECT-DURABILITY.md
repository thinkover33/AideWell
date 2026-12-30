# Project durability and portable recovery (design)

Status: structured project memory is implemented in the initial slice described in [project memory](AIDEWELL-PROJECT-MEMORY.md); export and complete restore remain planned. Small, explicitly retained file snapshots are described in [project artifacts](AIDEWELL-PROJECT-ARTIFACTS.md).

## Baseline and failure boundary

The inherited Agent Project stores handoffs in SQLite (the existing
`Store.AcceptReport` transaction binds an accepted report to its generation)
and editable shared Markdown under `agent-projects/<id>/context`. The existing
SQLite backup facility does not include the context directory. Copying the
database and a live mutable directory independently also cannot guarantee
that both describe the same accepted revision.

## Proposed ownership model

- Keep new structured facts, decisions, revision identifiers, provenance,
  and their acceptance status in transactional project-scoped SQLite records.
  A draft or a superseded revision must never appear as the current accepted
  fact. Preserve prior revisions for history, not as competing current facts.
- Existing editable Markdown remains an editable draft workspace, with clear
  distinction between draft content and accepted knowledge. Render versioned
  Markdown views and search indexes from accepted records; rebuild derived
  indexes deterministically instead of treating them as another source of truth.
- For owned artifacts that are too large for SQLite, finalize an immutable
  content-addressed copy (hash, size, project ownership) before committing a
  reference to it. A failed database transaction may leave an unreferenced
  blob, but a committed reference must not point to a half-written blob.
  Preserve referenced blobs across worker workspace cleanup and export.
- Distinguish owned artifacts from links to external research folders,
  datasets and Git repositories. Never recursively copy external roots,
  follow links out of a project, or export provider credentials by default.
  Unavailable external roots are reported as requiring relinking.

## Snapshot and restore

A portable export is a versioned, integrity-checked manifest plus the
consistent project records and exactly the owned artifact versions referenced
by those records. Read the references from the snapshot, not from a later
live database view, and retain those artifacts until export finalization.
If a mutable context directory is still canonical for some data, first
provide a quiesced export that excludes concurrent writers; do not describe
a best-effort copy as an atomic portable snapshot.

Import into a new location must validate schema compatibility, digest and
size, path containment, project ownership, and referential integrity before
publishing the imported project. Use platform-safe paths (including Windows
paths with spaces and Unicode); reject traversal, links, duplicate names and
case-folding collisions. Do not overwrite an existing project implicitly.
Do not import credential material, live process handles, or absolute
executor paths as runnable configuration.

Portable import is distinct from same-host crash recovery. Crash recovery may
reconcile a persisted launch intent against a verified live executor receipt.
Import is inert: imported running work is historical/interrupted, and must not
silently replay an executor launch, queued notification or external operation.
An operator can explicitly relink resources and resume eligible work.

## Acceptance tests

1. Create two projects with different accepted facts. In one project accept
   v1 with source reference and an owned artifact, then leave v2 as an
   unaccepted proposal. Verify short CJK queries (e.g. `夹爪`) and mixed
   mathematical notation (e.g. `π₀.₅`) retrieve only the scoped current
   accepted version, with provenance, before and after a process restart.
2. Export at the v1-accepted/v2-draft boundary; concurrently change a draft
   or advance another revision. Restore into a distinct clean home
   (including a Windows-native test). The restored accepted view and
   artifact bytes must correspond to one snapshot. Verify history, source
   identity and artifact contents, not merely record counts.
3. Remove an external input folder before import; require relinking and do
   not copy its dataset. Inspect the archive for absence of synthetic
   credentials and unrelated project files.
4. Corrupt an artifact or manifest, introduce unsafe archive paths, or
   interrupt import; fail cleanly without a partially visible project.
5. Import interrupted jobs with mock executor launch counters; assert zero
   launches and zero external deliveries during import and initial startup.
   Separately exercise explicit resume and same-host crash recovery so the
   two paths cannot accidentally share automatic replay semantics.

Until these tests pass, the inherited database backup and separate context
copy are partial backups; document this limitation in the trial. Prefer the
existing SQLite-backed project/task store and backup primitives over a new
database service.
