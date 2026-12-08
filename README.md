# gotohp

![demo](readme_assets/app_demo.webp)

Unofficial Google Photos Desktop GUI Client

- Unlimited uploads (can be disabled)
- Drag-and-drop file upload interface
- Credential management
- Real-time upload progress tracking
- Configurable upload threads
- Individual files or directories uploads, with optional recursive scanning
- Pairs RAW and JPEG files with the same filename stem in the same folder (enabled by default)
- Skips files already present in your account
- CLI mode
- Configurable, persistent upload settings (stored in "%system config path%/gotohp/gotohp.config")  
   You can force local config by creating empty gotohp.config next to executable.

## [Download](https://github.com/xob0t/gotohp/releases/latest)

Nix users on Linux, see [nix/README.md](nix/README.md).

## CLI usage

Download the `gotohp-cli` release artifact for your platform. It runs without the GUI.

```shell
gotohp-cli upload /path/to/photos --recursive --threads 5
gotohp-cli creds add "<oauth_token cookie value>"   # Embedded Setup sign-in, see below
gotohp-cli creds add "androidId=..."                 # or a raw credential string
gotohp-cli creds add - < token.txt                   # or read either from stdin
gotohp-cli creds set user@gmail.com
```

The CLI shares the config file with the GUI, but reads only the stored credentials from it. Everything else (proxy, quality, upload behaviour) is set by flags, so a scripted run is unaffected by preferences changed in the GUI. Pass `--config <path>` to use a different config file and `--account <email>` to upload with a specific stored account.

Run `gotohp-cli help` or `gotohp-cli upload --help` for all commands and options.

The GUI binary runs the same CLI when given a command, e.g. `gotohp upload ...`.

## RAW + JPEG pairing

A RAW file and a JPEG that share a directory and a case-insensitive filename stem are uploaded as one item. The JPEG is the display primary; the RAW is uploaded alongside it. Both components are committed in one `CreateMediaItems` request with the same `estimatedCaptureTime`, filesystem timestamps, and filename stem so Google Photos receives one capture instead of two unrelated files. Both components are checked for duplicates, and **Delete from host** removes both only after the pair succeeds.

Pairing is enabled by default. Disable it with the **Pair RAW + JPEG** setting or `--pair-raw-jpeg=false`. Recognized RAW extensions include `.nef`, `.dng`, `.cr2`, `.cr3`, `.arw`, `.orf`, `.raf`, `.rw2`, `.pef` and `.sr2`.

Google Photos still owns the final grouping decision. Make sure **Stack similar photos** is enabled in Google Photos (Settings → Photos view); gotohp cannot change that account-level preference.

Already-uploaded pairs are skipped because both SHA-1 hashes exist remotely. To repair one, enable **Force Upload** and upload the pair again: gotohp re-sends both components in one `CreateMediaItems` request with the shared capture metadata, which is the app's best-effort path to group the existing items.

**Update Existing Photos to RAW + JPEG** is a nested, default-off option (CLI: `--update-existing-photos-to-raw-jpeg`, requires `--pair-raw-jpeg`). When the JPEG already exists in Google Photos, gotohp uploads only the RAW and commits it with the existing JPEG's SHA-1 in `reconcileInfo`, mirroring the Live Photo repair path. Both local files are still required.

## Albums

Auto Album names albums from folders at the configured level. Album keys are cached per account in `albums.json` next to `gotohp.config`, so a later run adds to the same album instead of creating another one with the same name. If the cached album was deleted, gotohp falls back to creating it and refreshes the cache.

## Sign in

### Option 1 - Embedded setup

1. Open gotohp and click **Add Google account**.
2. Click **Open Google sign-in** and sign in with the account you want to add.
3. Sign in on the Google Embedded Setup page and click **I agree**. The page may keep loading forever; this is expected.
4. Open the browser developer tools. Under Application or Storage, open Cookies for `accounts.google.com`.
5. Copy only the value of the `oauth_token` cookie and paste it into gotohp.
6. Click **Connect account**.

From the CLI, open the same page yourself and run `gotohp-cli creds add "<oauth_token value>"`.

### Option 2 - ReVanced. No root required

<details>
  <summary><strong>Click to expand</strong></summary>

1. Install Google Photos ReVanced on your android device/emulator.
   - Install GmsCore [https://github.com/ReVanced/GmsCore/releases](https://github.com/ReVanced/GmsCore/releases)
   - Install patched apk [https://github.com/RookieEnough/Morphe-AutoBuilds/releases](https://github.com/RookieEnough/Morphe-AutoBuilds/releases) or patch it yourself
2. Connect the device to your PC via ADB.
3. Open the terminal on your PC and execute

   Windows

   ```cmd
   adb logcat | FINDSTR "auth%2Fphotos.native"
   ```

   Linux/Mac

   ```shell
   adb logcat | grep "auth%2Fphotos.native"
   ```

4. If you are already using ReVanced - remove Google Account from GmsCore.
5. Open Google Photos ReVanced on your device and log into your account.
6. One or more identical GmsCore logs should appear in the terminal.
7. Copy text from `androidId=` to the end of the line from any log.
8. That's it! 🎉

</details>

### Option 3 - Official apk. Root required

<details>
  <summary><strong>Click to expand</strong></summary>

1. Get a rooted android device or an emulator.
2. Connect the device to your PC via ADB.
3. Install [HTTP Toolkit](https://httptoolkit.com)
4. In HTTP Toolkit, select Intercept - `Android Device via ADB`. Filter traffic with

   ```text
   contains(https://www.googleapis.com/auth/photos.native)
   ```

   Or if you have an older version of Google Photos, try

   ```text
   contains(www.googleapis.com%2Fauth%2Fplus.photos.readwrite)
   ```

5. Open Google Photos app and login with your account.
6. A single request should appear.  
   Copy request body as text.
7. Add that credential string in gotohp.
8. If gotohp asks for a token binding key, keep the rooted device connected and click `Read from ADB`. gotohp will read the account's `lstBindingKeyAlias` from Android AccountManager and save it into the credential.

#### Troubleshooting

- **No Auth Request Intercepted**
  1. Log out of your Google account.
  2. Log in again.
  3. Try `Android App via Frida` interception method in HTTP Toolkit.
- **Token binding key not found**
  1. Make sure the same Google account is present on the connected device.
  2. Make sure root is available to ADB.

</details>

## Build

Requirements: Go 1.27+, Node 24+ and npm.

Linux GUI build:

```shell
scripts/build.sh linux
```

Native builds need GTK4 and WebKitGTK development packages. Debian/Ubuntu:

```shell
sudo apt install pkg-config gcc libgtk-4-dev libwebkitgtk-6.0-dev
```

When those packages are missing, the script falls back to Docker and builds a cached
`gotohp-build-linux-amd64` image on first use.

Windows GUI build on Windows (PowerShell):

```powershell
.\scripts\build.ps1
```

Windows GUI cross-build from Linux:

```shell
scripts/build.sh windows
```

Both scripts build `frontend/dist` first and write `bin/gotohp` or `bin/gotohp.exe`.
Set `SKIP_FRONTEND=1` (or `-SkipFrontend` on PowerShell) to reuse an existing frontend build.
`build/windows/info.json` is embedded by `version.go`, so every GUI build requires it.

For the full Wails toolchain and packaging, follow the official guide:
[https://v3.wails.io/getting-started/installation/](https://v3.wails.io/getting-started/installation/)
