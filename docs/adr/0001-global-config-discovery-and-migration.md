# Global config discovery and migration

Released v0.1.0 loaded a hardcoded `./config.yml` from the invocation directory, with no environment override and no platform logic. The next release reads one user-level **Global config** at `os.UserConfigDir()/lazycli/config.yml` (XDG on Linux, `~/Library/Application Support` on macOS, `%AppData%` on Windows), overridable by the `LAZYCLI_CONFIG` environment variable, and first-run creation happens through `lazycli config edit`, which writes a starter config when none exists. We explicitly decided against migrating existing invocation-directory `config.yml` files: the project is early, with no users beyond the author, so legacy local files become inert instead of being copied, honored as a fallback, or moved by a migrate command.

## Considered Options

- **Path:** an XDG location on every OS, or a single `~/.lazycli/config.yml` dotfile — rejected in favor of native per-OS conventions via `os.UserConfigDir`.
- **Migration:** automatic one-time copy, temporary local fallback, or an explicit `lazycli config migrate` command — all rejected because no existing users need preservation; each would add machinery and silent-behavior risk for no one's benefit. If the project gains users before this ships, a migration window is cheapest before that release.

## Consequences

- Existing per-directory `config.yml` files (including the repo's own example) stop being read; the README and installer documentation must teach the **Global config** location instead.
- The **Config** schema is unchanged, so existing file content remains valid when placed at the **Global config** path.
- Whether the installer seeds the **Global config** is a separate decision (installer config lifecycle).
