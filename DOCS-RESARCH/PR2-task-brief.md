# PR2 Task Brief: UI Workspace + Visuellt Språk

## Mål

När man startar en session ska man omedelbart se:
- Var man är (mode/provider/skills/auto-approve) med tydlig visuell hierarki
- Vem som jobbar (agents) + vad som händer nu (current step)
- Vad som ändras (changed files) + preview innan approval
- Levande men inte stökig terminal: spinners, korta statusrader, tydliga sektioner

---

## 1. WORK header-rad (ny hierarki)

### Beskrivning
Överst: en enda kompakt rad som alltid visar Mode, Provider, Skills, Auto-approve. Auto-approve ska "sticka ut" visuellt vid risk.

### Filer att ändra
- `internal/tui/components/header.go` – ny header-layout eller utökad
- `internal/tui/model.go` – ev. nya fält för header
- `internal/tui/styles/` – färger för risk/accent

### Copy / Labels
- Mode: `mock` | `real` (ingen förkortning)
- Provider: `{name}` (t.ex. `mock`, `openai`)
- Skills: `on (N)` | `off`
- Auto-approve: `on` | `off` – med visuell accent när `on`

### Acceptance
- [ ] På smala terminaler wrappar eller komprimeras till ikoner/labels
- [ ] Mode/provider tydligare än idag utan extra textmassa
- [ ] Auto-approve on syns tydligt (accentfärg/badge)

---

## 2. TASKS/QUEUE i sidebar

### Beskrivning
Ny sektion "TASKS" som visar senaste 5–15 work items i tidsordning. Varje item har status: running (spinner), blocked (approval), done (check), failed (x).

### Dataflöde (från events)
- `EventToolCallStart` → skapa item (role + tool + short args hint)
- `EventToolApprovalNeeded` → markera blocked
- `EventToolCallDone` → done eller failed beroende på resultat

### Filer att ändra
- `internal/tui/model.go` – `workItems []workItem` med role, tool, argsHint, status
- `internal/tui/view.go` – sektion TASKS, `sidebarTaskLines()`
- `internal/agent/loop.go` – Event har redan Role, inget nytt behövs

### workItem-struct (förslag)
```go
type workItem struct {
    Role      agent.AgentRole
    ToolName  string
    ArgsHint  string   // "main.go", "grep \"timeout\" in internal/"
    Status    string   // "running" | "blocked" | "done" | "failed"
    StartedAt time.Time
    ToolCallID string
}
```

### Copy / Labels
- Sektion: `TASKS`
- Format per rad: `{RoleDisplayName}: {tool} {argsHint}` t.ex. `RepoScout: grep "timeout" in internal/...`
- Status-visuellt: spinner (running), lock/prompt (blocked), ✓ (done), ✗ (failed)
- Empty: `tasks: none`

### Acceptance
- [ ] Man ser vad som hänt i sessionen utan att scrolla chatlogg
- [ ] Blocked items syns och kopplas till approval-prompten
- [ ] Max 15 items, nyast överst eller äldst överst (specifiera: nyast överst)
- [ ] Snapshot-test: TASKS-sektion efter mock-run med list_dir + grep + edit_file

---

## 3. CHANGED FILES (CHANGES-sektion)

### Beskrivning
Ny sektion "CHANGES" som visar filer som ändrats i sessionen. Typ: created | modified | touched. Senaste roll som ändrade (PatchSmith).

### Dataflöde
- `EventToolCallDone` för `write_file` → skapa fil, status created (ny) eller modified (befintlig)
- `EventToolCallDone` för `edit_file` → modified
- Parsera `ToolInput` (JSON) för path

### Filer att ändra
- `internal/tui/model.go` – `changedFiles []changedFile`
- `internal/tui/view.go` – sektion CHANGES, `sidebarChangedFilesLines()`

### changedFile-struct (förslag)
```go
type changedFile struct {
    Path   string
    Change string // "created" | "modified" | "touched"
    Role   agent.AgentRole
}
```

### Copy / Labels
- Sektion: `CHANGES`
- Format: `{path} ({change}, {RoleDisplayName})` t.ex. `main.go (modified, PatchSmith)`
- Empty: `changes: none`

### Acceptance
- [ ] Efter första write/edit dyker filen upp
- [ ] Listan deterministisk i mock (snapshot)

---

## 4. PREVIEW före approval

### Beskrivning
När PatchSmith ber om approval för write_file/edit_file visas en preview-yta.

**write_file:**
- Filpath + sammanfattning ("create/overwrite, X bytes")
- Kort content preview (början/slut eller första rader)

**edit_file:**
- Filpath
- old_string → new_string (trunkerade med "...")
- Snippet runt old_string och hur det blir (om möjligt)

### Filer att ändra
- `internal/tui/model.go` – `pendingApproval` utökas med preview-data
- `internal/tui/view.go` – preview-panel (kan vara under input eller i sidebar när approval aktiv)
- `internal/agent/loop.go` – EventToolApprovalNeeded har redan ToolInput; TUI parsar för preview

### Preview-struct (förslag)
```go
type approvalPreview struct {
    ToolName   string
    Path       string
    Summary    string   // "create, 42 bytes" | "overwrite, 128 bytes" | "replace in main.go"
    ContentPreview string  // för write: första 3–5 rader
    OldSnippet string   // för edit: kontext runt old_string
    NewSnippet string   // för edit: samma rad med new_string
}
```

### Copy / Labels
- Preview-header: `Preview`
- write_file: `{path}: {create|overwrite}, {N} bytes`
- edit_file: `{path}: replace` + snippet
- Tillsammans med approval-prompt: "PatchSmith: approve write_file (write)? [y/n]"

### Acceptance
- [ ] Approval känns som informerat beslut
- [ ] "PatchSmith: approve …?" synlig samtidigt som preview
- [ ] Snapshot: preview render för write_file och edit_file

---

## 5. Agentstatus levande (spinner + last action)

### Beskrivning
AGENTS-sektionen utökas: spinner för "working", "last action" per agent (tool + fil/query).

### Filer att ändra
- `internal/tui/view.go` – `sidebarAgentLines()` utökas
- `internal/tui/model.go` – `agentLastAction map[agent.AgentRole]string`

### Copy / Format
- Idle: `RepoScout: idle`
- Working: `RepoScout: ⋯ grep "validator"` (spinner + last action)
- Done: `PatchSmith: ✓ edit_file main.go`
- Waiting approval: `PatchSmith: ⏸ write_file test.go`

### Ikonografi (konsekvent)
- working: `⋯` eller animerad spinner
- done: `✓`
- blocked: `⏸` eller `🔒`
- failed: `✗`

### Acceptance
- [ ] En blick räcker för att förstå vad som pågår
- [ ] Last action uppdateras från events

---

## 6. Visuellt språk (spacing, separators, typografi)

### Beskrivning
Standardisera sidebar: samma rubrikstil, padding, separator. Konsekvent ikonografi. "Calm default" – färg för signal.

### Filer att ändra
- `internal/tui/view.go` – `renderSidebar`, `appendSection`
- `internal/tui/styles/` – tema, färger
- `internal/tui/components/` – ev. gemensamma komponenter

### Krav
- Samma rubrikstil för alla sektioner
- Konsekvent padding (t.ex. 1 blank rad mellan sektioner)
- Ingen överdriven färg – accent för viktiga signaler
- Text wrapping snygg, undvik långa rader

### Acceptance
- [ ] Ser "byggt" ut, inte ihoplappat

---

## 7. Snapshot-tester

### Scenarier
1. **Sidebar med TASKS + CHANGES + AGENTS**
   - Mock-run: prompt som triggar list_dir, grep, edit_file
   - Ev. approval needed för edit_file (om mock stödjer)
   - Snapshot: `TestWhenMultiToolSessionRunsSidebarShowsTasksChangesAgents`

2. **Preview render**
   - Skapa model med `pendingApproval` + preview-data för write_file
   - Snapshot: `TestWhenApprovalPendingPreviewRendersCorrectly`
   - Samma för edit_file: `TestWhenEditFileApprovalPendingPreviewRendersCorrectly`

### Format
- Använd `strings.Join` av relevanta rader eller `renderSidebar` output
- Normalisera ANSI (strip eller stable) för deterministisk diff
- Golden file eller inline expected string

---

## Implementeringsordning (rekommenderad)

1. **TASKS** – work items från events (modell + view)
2. **CHANGES** – changed files från write/edit events
3. **Preview** – utöka pendingApproval + preview-panel
4. **Agent last action + spinner** – utöka AGENTS-sektionen
5. **WORK header** – ny header-layout
6. **Visuellt språk** – standardisera sidebar, ikonografi
7. **Snapshot-tester** – lägg till/uppdatera

---

## Filer som påverkas (sammanfattning)

| Fil | Ändringar |
|-----|-----------|
| `internal/tui/model.go` | workItems, changedFiles, agentLastAction, approvalPreview |
| `internal/tui/view.go` | TASKS, CHANGES, preview-panel, agent last action, ikonografi |
| `internal/tui/components/header.go` | WORK-rad, mode/provider/skills/auto-approve |
| `internal/tui/styles/*` | accent för auto-approve, konsekvent styling |
| `internal/providers/mock/provider.go` | ev. fler triggers för edit_file + approval |
| `*_test.go` | snapshot-tester |

---

## Strings / Copy (snabbreferens)

```
TASKS
tasks: none
{Role}: {tool} {args} [⋯|✓|⏸|✗]

CHANGES  
changes: none
{path} ({change}, {Role})

AGENTS
{Role}: {idle|⋯ last action|✓ last action|⏸ last action}

Preview
{path}: {create|overwrite|replace}, {detail}
[content snippet]
```
