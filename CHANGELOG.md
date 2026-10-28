# Changelog

## [Unreleased]

### Added
- RAW + JPEG pairing: files with the same filename stem in the same folder upload as one item. Both blueprints are committed in one `CreateMediaItems` request with a shared `estimatedCaptureTime`, filesystem timestamps and filename stem. Enabled by default; disable with the GUI setting or `--pair-raw-jpeg=false`.
- Auto Album folder level: recursive uploads can name albums at 0 (file's folder), 1 (parent), or any higher folder level. Exposed in Settings and as `--album-folder-level` with `--album AUTO`.
- GUI build scripts: `scripts/build.sh` for Linux and Windows cross-builds, `scripts/build.ps1` for native Windows builds. Linux falls back to Docker when GTK4/WebKitGTK development packages are missing.
