# Changelog

## 6.1.0 (2026-12-06)

### 🎯 Core

- ✨ **Multi-address RPC configuration**: Decode `rpc.listen` as either a single string or a list of strings via `tcplisten.Addresses` and export the first address to the `RR_RPC` worker environment variable. See [PR #175](https://github.com/roadrunner-server/server/pull/175) and [roadrunner#2448](https://github.com/roadrunner-server/roadrunner/issues/2448).
- 📦 **Dependencies**: Update `github.com/roadrunner-server/tcplisten` to `v1.7.0`.
