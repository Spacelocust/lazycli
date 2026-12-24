package config

// Starter is the Starter config: the minimal initial Config written by
// "lazycli config edit" on first run. It is byte-identical to the v0.1.0
// installer starter — one ls Profile registering the ls Registered command,
// with a single confirmed rm -rf $0 delete Key binding demonstrating the $0
// Placeholder — and owned solely by the CLI so the installer heredoc and this
// constant cannot drift. It passes the strict loader, so a first-run edit
// that changes nothing validates cleanly.
const Starter = `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
`
