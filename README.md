# plugin-marketplace

Publishes the skills of an [OpenCharly](https://github.com/opencharly/charly) project and of the
projects it imports as one marketplace, which Claude Code, Codex and pi install from.

It serves the one word `marketplace`, in two roles:

| Role | What it is |
|---|---|
| the kind `marketplace` | says what the marketplace is called, who keeps it, and which families of skills it has |
| the command `charly marketplace`, subcommand `generate` | writes the marketplace's files into the project |

The plugin is part of the `charly` binary, so there is nothing to install.

## Use it

Write a `marketplace:` node into the `charly.yml` of the project that publishes the skills, and import
the projects the skills come from:

```yaml
repo: example/shop
import:
    box: '@github.com/opencharly/plugin-box:latest'

shop:
    marketplace:
        description: The skills of the shop.
        caption: Shop
        imprint: example-shop
        keeper: example
        codebase: example/shop
        license: MIT
        family:
            build:
                bundle: shop-build
                caption: Build
                description: Building boxes.
```

Then run, anywhere in the project:

```bash
charly marketplace generate
```

It prints each file it wrote or removed. With `--format json` it prints the same as JSON.

## What it writes

| File | For |
|---|---|
| `<family>/skills/<skill>/SKILL.md` and its `references/` | every harness |
| `<family>/agents/<agent>.md` | Claude Code |
| `<family>/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` | Claude Code |
| `<family>/.codex-plugin/plugin.json`, `.agents/plugins/marketplace.json` | Codex |
| `<family>/.mcp.json`, when the family has MCP servers | Claude Code and Codex |
| `package.json` | pi |
| `profiles.json` | an installer that takes the families of one profile |
| `.well-known/skills/index.json` | a client that looks skills up by address |
| `DISPATCHER.md` | a rulebook: the table that says which skill to load for what |

A run changes only the files that differ, and removes the pages of a skill that is gone. The files at
the root of the project in this table are the command's own, and it overwrites them. Below a family, a
page is the command's when its first line below the frontmatter is the `GENERATED` banner, and the
three manifests are when their directory holds such a page. The run never changes or removes any other
file: a plugin you wrote stays, also when the catalog names it. When a file of yours stands where a
file of a family belongs, the command stops before it changes anything.

## Which skills are published

Every skill of the project itself and of the projects in its own `import:`. A project that only one of
those imports adds nothing: import it too, to publish its skills. Each skill needs a `family` that the
marketplace declares, and each declared family needs at least one skill or agent definition.

## Develop

```bash
go test ./...
go test ./params -update   # after a change below schema/
```

The skill for working with a marketplace is
[`.agents/skills/marketplace/SKILL.md`](.agents/skills/marketplace/SKILL.md).
