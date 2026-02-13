# Example Skill

Add a skill by creating a directory with a `skill.json` manifest.

## commit-message

Creates a tool that generates conventional commit messages.

**Directory layout:**

```
.codegentic/skills/commit-message/
  skill.json
  commit-msg.sh
```

**skill.json:**

```json
{
  "name": "commit_message",
  "description": "Generate a conventional commit message from a short summary"
}
```

**With entrypoint (exec):**

```json
{
  "name": "commit_message",
  "description": "Generate conventional commit message",
  "entrypoint": "./commit-msg.sh",
  "permission": "read"
}
```

Place in:
- `.codegentic/skills/` (per repo)
- `./skills/` (per repo)
- `~/.codegentic/skills/` (global)

Precedence: repo dirs first, then user dir. Duplicate names in later dirs are skipped.
