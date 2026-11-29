# Skills

Read this when the user asks to create, install, update, import, list or remove skills.

A skill is a folder with a `SKILL.md` file and optional `scripts/`, `references/` and `assets/` folders. `SKILL.md` starts with front matter (`name` and `description`) and then holds the instructions. Pandora keeps the user's skills in one library and copies each skill to every connected AI client. Create and change skills through Pandora, never directly in a client's skills folder (like `~/.claude/skills`), so every client gets them.

## Create a skill

1. Run `pandora skill new <name> --description "<what it does and when to use it>"`. The name uses lowercase letters, digits and single hyphens, up to 64 characters. The description decides when an AI loads the skill: say what it does and when to use it, in one or two sentences.
2. Write the instructions in the `SKILL.md` at the path the command prints. Keep the front matter. Keep `SKILL.md` under 500 lines: move long reference material to `references/` and say in `SKILL.md` when to read each file. Put scripts in `scripts/` and say how to run them.
3. Run `pandora skill sync` so every client gets the new version.

To change one of the user's skills, edit the files in its folder (`pandora skill list --json` shows the path), then run `pandora skill sync`. Only change skills the user asks you to change.

## Install a skill from somewhere else

A skill from someone else is instructions and scripts that every AI client will follow, so only the user installs one.

1. See what a source has: `pandora skill add <source> --list`. A source is `owner/repo` on GitHub, `owner/repo@<tag>`, a GitHub or GitLab URL (also of a subfolder), any git address, a local folder, or an `https` link to a `SKILL.md`, `.zip` or `.tar.gz`.
2. Tell the user what you found and ask them to run this in their own terminal: `pandora skill add <source> --skill <name>`. It shows every file and asks them to confirm. Never try to get around this confirmation.

Updates work the same way: `pandora skill check` lists new versions, and the user runs `pandora skill update` in their terminal.

## Other commands

- `pandora skill list` shows each skill, where it came from and whether every client has the latest copy.
- `pandora skill import` lists skills the user already installed in one client, for example with `npx skills`, that are not in Pandora yet. `pandora skill import <name>` brings one in so the other clients get it too.
- `pandora skill remove <name> --yes` deletes a skill from the library and from every client. Ask the user before you remove one.
- When `pandora skill list` says `conflict in <client>`, that client already has a skill with the same name that Pandora did not create. Tell the user and leave it as it is.
