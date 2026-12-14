# Build Directory

The build directory is used to house all the build files and assets for your application. 

The structure is:

* bin - Output directory
* darwin - macOS specific files
* windows - Windows specific files

## Mac

The `darwin` directory holds files specific to Mac builds.
These may be customised and used as part of the build.

The directory contains the following files:

- `Info.plist` - the main plist file used for Mac builds. The build adds the version from `version.txt`.
- `Info.dev.plist` - same as the main plist file but used when building using `task dev`.

## Windows

The `windows` directory contains the manifest and installer files used for Windows builds.
These may be customised for your application.

- `icon.ico` - The icon used for the application. If you wish to use a different icon, simply replace this file
  with your own.
- `installer/*` - The files used to create the Windows installer.
- `wails.exe.manifest` - The main application manifest file.