# Upstream provenance

AideWell independently builds on the work of the Kandev authors and contributors.

- Upstream repository: https://github.com/kdlbs/kandev
- Imported release: `v0.111.0`
- Upstream commit: `0a73c8bf962e66c107537f44cb6af7090ceceae5`
- Import method: tracked source snapshot via `git archive`; this independent repository does not import the upstream Git history. For history and contributor attribution, refer to the pinned upstream commit and its history.
- License: upstream GNU AGPL v3.0, preserved in `LICENSE`; original copyright and notices in source files are retained.

## Initial changes

The initial adaptation adds an AideWell README, roadmap, and this provenance document. It preserves the upstream README as `README.KANDEV.md`. Upstream GitHub Actions workflow definitions are archived in `.github/upstream-workflows/` rather than enabled in the new repository. This avoids unintended upstream publishing, notifications, or CI jobs. No AideWell feature implementation or validated release is claimed by the import.

Upstream source: https://github.com/kdlbs/kandev/tree/0a73c8bf962e66c107537f44cb6af7090ceceae5
