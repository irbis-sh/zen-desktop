# Requirements

- [Go](https://go.dev/dl/) (see the required version in the [go.mod](../../go.mod) file).
- [Node.js + npm](https://nodejs.org/en/download/) (check the required version in the [frontend/package.json](/frontend/package.json) file).
- [Wails v3](https://v3.wails.io).
  - We intentionally use one minor version behind latest for stability. It's recommended to install the matching version to avoid compatibility issues:
  ```bash
  # run from project root; on Linux, add -tags gtk3
  go install "github.com/wailsapp/wails/v3/cmd/wails3@$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)"
  ```

  - After installation, run `wails3 doctor` to ensure you have the required dependencies.
- [Task](https://taskfile.dev/installation/). Development mode and builds run through it.
- [golangci-lint](https://golangci-lint.run/welcome/install/).
