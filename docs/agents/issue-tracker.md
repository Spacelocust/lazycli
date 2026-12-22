# Issue tracker: Local Markdown

Issues and specs for this repo live as markdown files in `.scratch/`.

## Conventions

- One feature per directory: `.scratch/<feature-slug>/`.
- The spec is `.scratch/<feature-slug>/spec.md`.
- Implementation issues are one file per ticket at `.scratch/<feature-slug>/issues/<NN>-<slug>.md`, numbered from `01`.
- `Labels:` records triage and wayfinder labels. `Status:` records workflow state; wayfinder tickets use `open`, `claimed`, or `resolved`.
- Comments and conversation history append under `## Comments`; wayfinder resolutions use `### Resolution`.

## When a skill says "publish to the issue tracker"

Create a new file under `.scratch/<feature-slug>/` (creating the directory if needed). Apply triage roles by adding the configured label string to `Labels:`.

## When a skill says "fetch the relevant ticket"

Read the file at the referenced path. The user will normally pass the path or issue number directly.

## Wayfinding operations

Used by `/wayfinder`. The **map** is a file with one **child** file per ticket.

- **Map**: `.scratch/<effort>/map.md` with the Notes / Decisions-so-far / Fog body.
- **Child ticket**: `.scratch/<effort>/issues/NN-<slug>.md`, numbered from `01`. `Type:` records `research`/`prototype`/`grilling`/`task`; `Status:` records `open`/`claimed`/`resolved`.
- **Blocking**: a `Blocked by:` line of ticket-name links near the top. A ticket is unblocked when every linked file is `resolved`.
- **Frontier**: scan `.scratch/<effort>/issues/` for open, unblocked, unclaimed files; first by number wins.
- **Claim**: set `Status: claimed` and save before any work.
- **Resolve**: append the answer under `## Comments` / `### Resolution`, set `Status: resolved`, then add a context pointer (gist + link) under `## Decisions so far` in `map.md`.
