# Changelog

## [Unreleased]

### Added
- Upload failures are listed in the GUI with the file and the API reason. RAW+JPEG commit errors name the failing component and both file sizes; responses are parsed per blueprint so a partial batch failure is no longer reported as success.
- Album reuse: AUTO album keys are cached per account in `albums.json` and reused on later runs.
- Auto Album merges directories that resolve to the same album name into one album per run.
- RAW + JPEG pairing: files with the same filename stem in the same folder upload as one item. Both blueprints are committed in one `CreateMediaItems` request with a shared `estimatedCaptureTime`, filesystem timestamps and filename stem. Paired uploads show a card with one progress bar per file. Enabled by default; disable with the GUI setting or `--pair-raw-jpeg=false`. Already-uploaded pairs can be re-sent with Force Upload to repair grouping.
- Update Existing Photos to RAW + JPEG: when the JPEG already exists, upload only the RAW and attach it through `reconcileInfo` using the JPEG SHA-1. Default off; GUI setting or `--update-existing-photos-to-raw-jpeg` (requires `--pair-raw-jpeg`).
- Auto Album folder level: recursive uploads can name albums at 0 (file's folder), 1 (parent), or any higher folder level. Exposed in Settings and as `--album-folder-level` with `--album AUTO`.
- GUI build scripts: `scripts/build.sh` for Linux and Windows cross-builds, `scripts/build.ps1` for native Windows builds. Linux falls back to Docker when GTK4/WebKitGTK development packages are missing.
