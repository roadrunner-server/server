# Changelog

## [6.2.1](https://github.com/roadrunner-server/server/compare/v6.2.0...v6.2.1) (2026-12-23)


### Miscellaneous Chores

* **release:** prepare v6.2.1 release ([607b254](https://github.com/roadrunner-server/server/commit/607b25408f3151d6447df7d25184afd00bc9dfbe))

## 6.2.0 (2026-12-09)

### 🎯 Core

- ✨ **Worker log channel**: Route worker standard error output through the optional `worker` logger channel when `logs.channels.worker` is configured, and fall back to the `server` channel when absent or `null`. Standalone workers (`NewWorker`), pools (`NewPool`), and optioned pools (`NewPoolWithOptions`) share this default while keeping caller-provided `WithStderrLogger` overrides intact. See [PR #177](https://github.com/roadrunner-server/server/pull/177) and [roadrunner#2423](https://github.com/roadrunner-server/roadrunner/issues/2423).
- 📦 **Dependencies**: Update `github.com/roadrunner-server/pool/v2` to `v2.1.0`, `github.com/roadrunner-server/goridge/v4` to `v4.0.2`, `github.com/spf13/afero` to `v1.16.1`, `golang.org/x/sys` to `v0.51.0`, and the Go toolchain in `go.mod` to `go1.27.5`.

## 6.1.0 (2026-12-06)

### 🎯 Core

- ✨ **Multi-address RPC configuration**: Decode `rpc.listen` as either a single string or a list of strings via `tcplisten.Addresses` and export the first address to the `RR_RPC` worker environment variable. See [PR #175](https://github.com/roadrunner-server/server/pull/175) and [roadrunner#2448](https://github.com/roadrunner-server/roadrunner/issues/2448).
- 📦 **Dependencies**: Update `github.com/roadrunner-server/tcplisten` to `v1.7.0`.
