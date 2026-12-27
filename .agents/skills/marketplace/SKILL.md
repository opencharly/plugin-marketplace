---
name: marketplace
description: |-
  Publishing a project's skills to the agent harnesses with `charly marketplace generate`: which skills a corpus has, where a published page comes from, adding, moving or retiring a skill or a family, and why a page is missing or stale. Use before editing a skill's file, a `marketplace:` node or the imports of a marketplace.
---

# marketplace — from a skill's file to an installed skill

A **corpus** is the generated half of a marketplace's repository: the pages, which are the skills and the
agent definitions, and the JSON manifests a harness installs them by. `charly marketplace generate` writes
it from the project whose `charly.yml` holds the `marketplace:` node, and from the projects that document
itself imports. Each skill and each agent definition is a `skill:` node in the `charly.yml` of its own repository.
The requirements named here (`D-…`) are in `DESIGN.md` of opencharly/opencharly.

## When to load

Before you edit the file of a skill or an agent definition, a `marketplace:` node or the imports of its
project, and when a skill or an agent definition is missing or stale in a harness.

## Rules that never bend

1. **Edit the source, never the page or a manifest.** Every page has a `GENERATED` banner; a manifest is
   JSON and has none. The text of a skill is in the file its node's `location` names, in the repository
   that defines the node.
2. **The `import:` of the marketplace's own document says what is published, and at which version.** The
   corpus has the skills of that project and of the projects it imports itself, never of those they
   import (D-KIND-7). When the load holds a second version of a repository, brought by another
   import, that version is not published: the rev the marketplace's own `import:` names is the one published.
3. **Families hold in both directions.** A skill whose `family` the marketplace does not declare is an
   error, and so is a declared family without a skill or an agent definition. Retire the last skill of a
   family together with the family.
4. **A moved import and its pages land together**, in one change.
5. **A harness installs a copy.** A page that has landed shows only after the harness updated its own
   (`/charly-internals:harness`).

## The procedure

1. **Change the source** and land it in its own repository. The merge gets a release tag by itself. A skill
   of the marketplace's own project needs only this change and steps 3 and 4.
2. **Move the import** in the marketplace's `charly.yml` to that tag (`/charly-build:reconcile`).
3. **Generate** in the marketplace's project, and look at the difference:

   ```bash
   charly marketplace generate
   git status --short
   ```

   Another run right after it says `0 written, 0 removed`. A run that writes files when you changed nothing finds a corpus
   that does not match its sources: a page or a manifest differs from what the source says, or the corpus
   lacks a source's pages. Commit what the run wrote.
4. **Commit** the document and the corpus together.

The last four rows below need steps 3 and 4 after the change.

| To do this | Change this |
|---|---|
| add, move or retire one skill or agent definition | its file and its `skill:` node, in its own repository (step 1), then steps 2 to 4 when that repository is imported, steps 3 and 4 when it is the marketplace's own project |
| rename a skill | its directory, the `name` in its file and its `location`, in its own repository (step 1), then the steps of the row above (D-VAL-27) |
| publish a new repository's skills | add its `import:` at a release tag (D-REF-3); declare the family it brings under `family:` of the `marketplace:` node |
| retire a repository | remove its `import:`; remove each family that is empty then |
| wire an MCP server for a family | `family.<name>.mcp_server` of the `marketplace:` node |
| choose what is enabled after an install | `settings.enabled_family` of the `marketplace:` node |

## When it goes wrong

After each change below, generate again.

| Symptom | Cause | The ONE action |
|---|---|---|
| "the marketplace has no family …" | the skill names a family nobody declares | declare the family, or correct the skill's `family` |
| "the family … has no skill and no agent definition" | its last page is gone | remove the family |
| "… and … are both …" | two nodes give one page | rename one of the two, in the repository that defines it |
| "… is there and is not generated" | a file somebody wrote stands where a file of a family belongs | move that file to another place, or delete it; the command changed nothing |
| "a corpus is written for the one marketplace of a project" | the project has no `marketplace:` node, or two | run it in the project whose `charly.yml` holds the one `marketplace:` node |
| a skill is missing without an error | its project is imported only by another import | add an `import:` of its repository, at a release tag |
| a harness shows another text than the source | the import does not name the release that has the source's text, or the harness has an earlier copy | when the import does not name it: steps 2 to 4; when the source did not change: update the harness (`/charly-internals:harness`) |

## References

- `references/cold-read.md` — the questions a fresh reader answers from this page before a change of it
  lands.
- `/charly-internals:guidance` — writing a skill.
- `/charly-build:reconcile` — moving imports to new releases.
