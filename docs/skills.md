# Skills

A skill is a folder of instructions an AI client loads when a task matches it. Pandora keeps your skills in one library and copies each one to every AI client connected to Pandora. You create or install a skill once, and Claude Code, Codex, OpenCode, Antigravity and Cursor all get it. Clients without a skills folder, like Claude Desktop, read them through Pandora's MCP server.

Skills follow the open [Agent Skills](https://agentskills.io) format, the same one `npx skills` uses:

```
review-pr/
  SKILL.md          name, description and instructions
  scripts/          optional: scripts the AI can run
  references/       optional: longer documents the AI reads when needed
  assets/           optional: templates and other files
```

`SKILL.md` starts with front matter:

```markdown
---
name: review-pr
description: Review a pull request. Use it when the user asks for a review of a PR or a diff.
---

# Review a pull request

1. Read the diff...
```

The `name` must match the folder name: lowercase letters, digits and single hyphens, up to 64 characters. `pandora` is reserved for Pandora's own skill. The `description` tells the AI when to use the skill, in up to 1024 characters.

## Create a skill

```sh
pandora skill new review-pr --description "Review a pull request. Use it when the user asks for a review of a PR or a diff."
```

Pandora creates the folder in your library and prints the path of its `SKILL.md`. Write the instructions there, then deliver the new version:

```sh
pandora skill sync
```

You can also ask your AI to create a skill. The Pandora skill tells it to use these commands, so the skill reaches every client and not only the one you are talking to.

## Install a skill

`pandora skill add` takes the same kinds of sources as `npx skills add`:

| Source | Example |
| --- | --- |
| GitHub repository | `anthropics/skills` |
| A tag, branch or commit | `anthropics/skills@v1.0`, or `--ref v1.0` |
| A folder of a repository | `anthropics/skills/skills/pdf`, or a GitHub or GitLab URL with `/tree/<ref>/<folder>` |
| Any git address | `https://gitlab.com/group/repo`, `git@github.com:me/private-skills.git` |
| A local folder | `./my-skills`, `~/work/skills` |
| A link to one file or an archive | `https://example.com/skill/SKILL.md`, `https://example.com/skills.zip`, `.tar.gz` or `.tgz` |

See what a source has before you install:

```sh
pandora skill add anthropics/skills --list
```

Install one or more skills:

```sh
pandora skill add anthropics/skills --skill pdf
pandora skill add anthropics/skills --skill pdf --skill docx
pandora skill add my-org/skills --all
```

Before anything is written, Pandora shows each skill with its files and marks the scripts, then asks you to confirm:

```
From github.com/anthropics/skills (commit e4bb5d9)

pdf: Use this skill whenever the user wants to do anything with PDF files...
  FORMS.md
  REFERENCE.md
  SKILL.md
  scripts/check_fillable_fields.py (script)
  ...
Skills are instructions your AI follows, and scripts it may run. Install only from sources you trust.
Install 1 skill(s)? [y/N]
```

Only you can install or update a skill: the confirmation needs a real terminal, outside your AI client, and has no flag to skip it. Your AI can look at a source with `--list` and tell you the command to run.

Git sources use the `git` installed on your machine, so private repositories work with the access you already have. Pandora only talks to git over `https` and `ssh`, and refuses an address with a password in it. Downloads are limited to 10 MB, archives to 1000 files and 25 MB when extracted, and symbolic links inside a skill are refused.

## Keep skills up to date

Pandora remembers where each installed skill came from, the commit and a hash of its files.

```sh
pandora skill check
```

lists the skills with a newer version and the files that changed. `pandora skill update` shows the same list and asks you to confirm before it replaces anything. If you edited an installed skill yourself, the list says your edits will be replaced.

A skill installed with a tag or commit stays on that version. A skill installed without one follows the default branch.

## Skills you already have

Skills you installed in one client before, by hand or with `npx skills`, stay where they are. Pandora never changes or deletes a skill folder it did not create.

```sh
pandora skill import
```

lists the skills found in your clients' skills folders that are not in your library yet. Import one to share it with your other clients:

```sh
pandora skill import frontend-design
pandora skill import --all
```

The original folder stays as it is. As long as it has the same content as the library, Pandora counts it as delivered and does not copy over it. When a client has a different skill with the same name, `pandora skill list` shows `conflict in <client>` and Pandora leaves that client alone.

## See and remove skills

```sh
pandora skill list
```

```
NAME       SOURCE                                   STATUS  DESCRIPTION
pdf        github.com/anthropics/skills/skills/pdf  ok      Use this skill whenever the user wants to do anything with P...
review-pr  created here                             ok      Review a pull request. Use it when the user asks for a revi...
```

| Status | Meaning |
| --- | --- |
| `ok` | Every connected client has the latest copy. `ok, edited` means you changed an installed skill. |
| `needs sync` | The library changed since the last copy. Run `pandora skill sync`. |
| `conflict in <client>` | That client has another skill with the same name, which Pandora did not create. |
| `invalid: <problem>` | The skill cannot be delivered until you fix the problem, for example a missing description. |
| `not delivered` | No client with skills is connected. Run `pandora install`. |

```sh
pandora skill remove review-pr
```

deletes the skill from the library and from every client.

## Where skills go

| Client | Folder |
| --- | --- |
| Claude Code | `~/.claude/skills/<name>` |
| Codex | `~/.agents/skills/<name>` |
| OpenCode | `~/.config/opencode/skills/<name>` |
| Antigravity | `~/.gemini/config/skills/<name>` |
| Cursor | `~/.cursor/skills/<name>`, only when Claude Code is not connected, because Cursor also reads `~/.claude/skills` |
| Claude Desktop and other MCP clients | The `pandora_skill` tool of `pandora serve` |

Gemini CLI reads `~/.agents/skills`, so it sees the skills Pandora delivers to Codex.

Pandora writes a copy of each skill, not a link, and marks the folder with a `.pandora-managed` file. The library lives in `~/.local/share/pandora/skills` (`pandora paths` prints it). It is outside `~/.config/pandora` on purpose, so you can keep your AI away from Pandora's config and still let it write the skills you ask for. See [Safety](safety.md#keep-your-ai-from-changing-the-rules).

`pandora install` delivers the library to a client it connects, `pandora uninstall` takes it back, and `pandora sync` updates both the Pandora skill and your skills.
