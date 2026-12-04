# Build Directory

The build directory holds the build configuration and assets. The tasks in [tasks/build](../tasks/build) use them.

- `bin` - Output directory.
- `appicon.png` - Source for the macOS `.icns` icon, generated on each build.
- `config.yml` - Wails development mode configuration, used by `task dev`.
- `version.txt` - Product version written into the macOS bundle, the Windows binary and installer, and the Nix package.

## Mac

- `Info.plist` - Plist for release builds. The build copies it into the bundle and adds the version.
- `Info.dev.plist` - Plist for live development builds.
- `entitlements.plist.in` - Entitlements template for signed builds.

## Windows

- `icon.ico` - Application and installer icon.
- `wails.exe.manifest` - Application manifest. The build replaces `@VERSION@` with the product version.
- `installer/project.nsi` - NSIS installer script. The build generates `wails_tools.nsh` next to it.
- `installer/resources/eula.txt` - Licence shown by the installer.

The version information embedded in `Zen.exe` (right click the exe -> properties -> details) is generated during the build.
