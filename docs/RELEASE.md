# Releasing

## A release

1. Change `Version` in `internal/host/host.go` and commit. This is the only place it is written.
2. Run the checks in [CONTRIBUTING.md](../CONTRIBUTING.md#test).
3. Build and sign the installers as described below.
4. Tag: `git tag v0.2.2 && git push origin v0.2.2`.
5. Create a release for the tag with the files from `dist/`, install each on a real computer, then publish it.

| File | For |
| --- | --- |
| `LivingRoom-<version>-macos.dmg` | Macs with Apple silicon, macOS 12 or later |
| `LivingRoom-<version>-macos-intel.dmg` | Intel Macs |
| `LivingRoom-<version>-windows-setup.exe` | 64-bit Windows 10 and 11, for the current user, without administrator rights |
| `Scout.resident`, `Penny.resident` | The example residents in English |
| `小研.resident`, `小秘.resident` | The same in Chinese. GitHub keeps only ASCII in file names: upload them as `Scout-zh.resident` and `Penny-zh.resident` with the Chinese names as labels |

`docs/images/social.png` is uploaded by hand under Settings › General › Social preview. `docs/images/banner.png` and `banner.zh.png` are the top of the READMEs. `scripts/shots.sh` draws all three; the tagline in them is set in `ui/fixtures/shot.html`.

### GitHub Actions

`test.yml` and `release.yml` are manual for now: pushes and tags do not start them. Start them on the Actions page. `release.yml` run on a tag also puts the files into a draft release; it stops if the tag and `Version` differ. Neither has completed a run yet.

## Building

```sh
scripts/build-macos.sh          # Apple silicon; add "intel" for the other one. Needs the Xcode command line tools
scripts/build-windows.sh        # also on a Mac, after brew install makensis
scripts/build-examples.sh       # the example residents only; build-macos.sh builds them too
```

The results are in `dist/`. The icons are committed. `cd desktop && go run ./tools/icons` makes them again, and with `-draw` draws them first (needs Chrome).

To try a build without touching your own residents, run `open --env LIVINGROOM_HOME=/some/empty/folder dist/LivingRoom.app` and choose a scratch results folder when moving a resident in.

## Signing and notarizing for macOS

The script takes everything from the environment. Without it, the app is signed ad hoc: it runs on the Mac that built it, and other Macs block it. You need a membership in the Apple Developer Program and a Developer ID Application certificate in the keychain.

```sh
# Once: store the login for the notary service in the keychain, here as "livingroom".
# It asks for the Apple ID, the team ID and an app-specific password from account.apple.com.
xcrun notarytool store-credentials livingroom

security find-identity -v -p codesigning           # the name of the certificate, or its SHA-1
export LIVINGROOM_SIGN_IDENTITY="Developer ID Application: Name (team ID)"
export LIVINGROOM_NOTARY_PROFILE=livingroom
scripts/build-macos.sh && scripts/build-macos.sh intel
```

- Set `LIVINGROOM_NOTARY_KEYCHAIN` if the profile is in a particular keychain file.
- With only `LIVINGROOM_SIGN_IDENTITY`, the app is signed but not notarized.
- The first time, macOS asks whether codesign may use the key. Choose "Always Allow", or it asks for every signature.
- The app is notarized before the disk image, so that a copy dragged out of it opens offline too.
- The app uses the hardened runtime without entitlements. It contains a single executable; a framework or helper added later has to be signed first.

### In GitHub Actions

Add these under Settings › Secrets and variables › Actions. Without `MACOS_CERTIFICATE` the installers are not signed; with it, the other four are required.

| Secret | Content |
| --- | --- |
| `MACOS_CERTIFICATE` | Certificate and private key exported as .p12, then `base64 -i certificate.p12` |
| `MACOS_CERTIFICATE_PWD` | The password of the .p12 file |
| `APPLE_ID` | The Apple ID for the notary service |
| `APPLE_TEAM_ID` | The team ID |
| `APPLE_APP_SPECIFIC_PASSWORD` | An app-specific password |

## Windows

The installer is not signed, and SmartScreen shows a warning: More info › Run anyway. Signing needs a code signing certificate or Azure's signing service, for three files: `LivingRoom.exe` before it is packed, the uninstaller (`!uninstfinalize` in NSIS) and the installer.

[TESTING-WINDOWS.md](TESTING-WINDOWS.md) lists what has been tried on a real PC and what to try before a release. `scripts/smoke-windows.ps1`, part of `release.yml`, installs it on a GitHub machine, opens a `.resident`, takes a screenshot and uninstalls it.
