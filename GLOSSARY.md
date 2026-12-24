# Lazycli

Language for configuring and interacting with command output in Lazycli.

## Language

**Config**:
The persisted collection of **Profiles**.
_Avoid_: Settings, preferences

**Global config**:
The single user-level **Config** shared across **Workspaces**.
_Avoid_: Global settings

**Local config**:
A **Config** stored in the invocation directory rather than as the **Global config**.
_Avoid_: Project config

**Starter config**:
The minimal initial **Config** used when none exists: a single `ls` **Profile** with one confirmed delete **Key binding**.
_Avoid_: Example config, default config

**Management command**:
An invocation in Lazycli's own command namespace, distinct from a **Registered command** executed through a **Profile**.
_Avoid_: Utility command, admin command

**Profile**:
A named command configuration that associates **Registered commands** with output parsing and **Key binding** definitions.
_Avoid_: User profile, environment profile

**Registered command**:
A complete command invocation that selects a **Profile** by exact, whitespace-normalized matching.
_Avoid_: Command prefix

**Row**:
One line of raw command output displayed after applying its **Profile**'s line-skip count. Escape decoding and embedded-newline filenames are outside the **Row** model.
_Avoid_: Parsed field

**Key binding**:
A **Profile**-specific association between a key, a help label, and an operation for the selected **Row**, optionally after confirmation.
_Avoid_: Shortcut

**Help overlay**:
The modal full-screen view of **Key binding** and applicable default-key help for the current **Profile**.
_Avoid_: Full-help columns, help page

**Action**:
One invocation of a **Key binding** for a selected **Row**, including its optional confirmation and operation result.
_Avoid_: Task

**Plan**:
A prepared **Action** whose operation kind, arguments or **Move** target, and interactivity have been validated for a selected **Row**.
_Avoid_: Action template

**Interactive action**:
An **Action** that temporarily yields terminal control to its child process.
_Avoid_: Foreground action

**Placeholder**:
A `$N` or `${N}` reference to the zero-based, whitespace-separated field N of the selected **Row**, occupying a complete command argument. N uses canonical decimal notation: `0` or a nonzero digit followed by digits. Multiple **Placeholders** are allowed; other `$` forms are invalid. `${N}` always means exactly field N; a final-argument `$N` is a **Trailing placeholder** instead.
_Avoid_: Column variable

**Trailing placeholder**:
A **Placeholder** in the final command argument that preserves the original **Row** substring from the start of field N through the end, including repeated spaces. `$0` starts at the Row start; ambiguous multi-space prefixes for non-zero fields are rejected. A final-argument `${N}` is an exact-field **Placeholder**, not a **Trailing placeholder**.
_Avoid_: Remainder variable

**Move**:
An operation written as `cd $N` that changes Lazycli's working directory to an existing directory and uses it for the current **Registered command** refresh and later actions. It cannot be interactive.
_Avoid_: Subprocess cd

**Workspace**:
The logical working directory used by the current **Registered command** and subsequent **Actions**, including changes made by **Move**.
_Avoid_: Process-global directory
