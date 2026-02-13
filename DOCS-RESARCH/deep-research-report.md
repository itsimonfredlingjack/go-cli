# Analytisk granskning av Codegentic CLI i repot itsimonfredlingjack/go-cli

## Executive summary

Jag har granskat repot och drar slutsatsen att det redan innehåller en relativt välbyggd “agent-loop + TUI”-kärna med streaming, verktygskörning och en tydligt separerad UI-lagerstruktur (modell/view/components/styles). Samtidigt finns flera produkt- och plattformsrisker som sannolikt kommer att blockera “nästa nivå” av agentisk CLI-upplevelse: (1) valideringsfel är tekniskt korrekta men användarovänliga, (2) provider-lagret är ojämnt (Anthropic-adaptern är i praktiken en stub som delegaterar till mock), (3) verktygsscheman saknar struktur (verktygsdefinitioner saknar parametrar/schema), och (4) det saknas en tydlig plugin-/extensibilitetsmodell för verktyg (och i praktiken även för providers), vilket gör att skalning till många verktyg, “skills” och multi-agent-samarbete riskerar att bli spretig.

De viktigaste design- och implementationsrekommendationerna jag skulle prioritera är:
1) Införa en “tool/skill”-plattform med tydliga tillstånd (read-only vs write), explicit användargodkännande, och ett minimalt plugin-protokoll (inspirerat av hur moderna agent-CLI:er jobbar med människa-i-loopen och “skills”). citeturn16view0  
2) Uppgradera fel- och hjälpsystem: valideringsfel måste mappas till faktiska flaggor och ge åtgärdsförslag (ex: `--timeout` format + exempel) i stället för taggar som `duration_gt_zero`. fileciteturn79file0L1-L1  
3) Normalisera provider-lagret: antingen markera Anthropic som “mock-backed scaffold” i UX och docs, eller implementera riktig Anthropic-streaming. I dagsläget kräver den API-nyckel men kör i praktiken mock-delegaten. fileciteturn81file0L1-L1  
4) UI/UX: repot har redan färger, sidopanel och “shortcuts overlay”, men saknar en tydlig agent-statusdashboard (per agent), progress-/jobblista och interaktiva “träd”/preview-flöden för fil- och patcharbete. Dessa element är väl etablerade mönster i TUI-ekosystemet och i moderna agent-CLI:er. citeturn5search0turn5search2turn16view0  

## Metod och källor

Jag började med den aktiverade connectorn **github** och gjorde en strukturerad genomgång av repots kod, dokumentation och tester (entrypoints, interna paket, beroenden, samt CLI/TUI-flöden). Därefter jämförde jag med primära/official källor för etablerade mönster i agent-CLI och terminal-UI, med fokus på: **Crush**, **gum**, **Auto-GPT**, **LangChain Deep Agents CLI**, **Textual** och **Rich**. fileciteturn77file2L1-L1 citeturn4view0turn16view0turn5search0turn5search2  

Jag prioriterade svenska källor där de fanns i samma kvalitetsklass, men för just dessa verktyg är de mest auktoritativa källorna i praktiken deras egna officiella docs/README (oftast engelska). citeturn4view0turn16view0turn5search0turn5search2  

## Repositoriegranskning

### Kommandon, flaggor och beteenden

Den praktiska CLI-strukturen ligger i `cmd/codegentic/main.go`, byggd med Cobra, där `codegentic` fungerar både som root-kommando och som “default chat-läge” (dvs: kör du utan subkommando startar den chat-flödet direkt). fileciteturn77file0L1-L1  

Jag ser följande “core commands”:

| Kommando | Flaggar (urval) | Beteende | Exitkod-mönster |
|---|---|---|---|
| `codegentic` (root) | globala persistent flags, se nedan | Startar chat-flöde (TUI om ingen `--prompt`) och felar på okända argument | 0 vid OK, 2 vid “usage”-fel, 1 vid runtimefel fileciteturn77file0L1-L1 |
| `codegentic chat` | `--prompt`, `--timeout` | `--prompt` kör one-shot utan TUI; annars TUI | 0/1/2 enligt validering och runtime fileciteturn77file0L1-L1 |
| `codegentic config show` | (inga subflags) | Skriver ut mergad config + “source order” | 0/1/2 fileciteturn77file0L1-L1 |
| `codegentic version` | (inga) | Skriver build-info (version/commit/date) | 0 fileciteturn77file0L1-L1 |
| `codegentic completion [shell]` | (shell arg) | Genererar completion-script för bash/zsh/fish/powershell | 0 om OK, 2 om fel shell/argcount fileciteturn77file0L1-L1 |

Globala flags (persistent) är: `--config`, `--app`, `--model`, `--session`, `--provider`, `--provider-base-url`, `--provider-api-key-env`, samt `--version/-v`. fileciteturn77file0L1-L1  

Konfigurationens “source order” är explicit (defaults + user config + local config + optional extra config via flag/env), och `config show` redovisar vilka källor som laddats. fileciteturn77file0L1-L1 fileciteturn77file16L1-L1  

### Entrypoints, intern struktur och beroenden

Entrypoint är `cmd/codegentic/main.go` som bygger en DI-container och skapar Cobra-kommandon. fileciteturn77file0L1-L1  

Repots interna paket är logiskt uppdelade:

- **Dependency injection / wiring:** `internal/di/*` (container, config loader factory, provider factory, tools factory, loop factory). fileciteturn77file12L1-L1  
- **Konfiguration:** `internal/config/*` (TOML-laddning, path-resolver, defaults, validering). fileciteturn77file16L1-L1  
- **Agent runtime:** `internal/agent/*` (streaming loop, retry/timeouts-policy). fileciteturn78file0L1-L1  
- **Providers:** `internal/providers/*` + subpackages (`openai`, `anthropic`, `mock`). fileciteturn87file0L1-L1  
- **Tools:** `internal/tools/*` (registry + error-tagging/klassificering). fileciteturn85file0L1-L1  
- **TUI:** `internal/tui/*` (Bubble Tea model, view/layout, components, styles, UI-state persist). fileciteturn82file0L1-L1  

Beroenden (urval) i `go.mod` visar att TUI bygger på Bubble Tea v2 + Lipgloss + Glamour (för markdown-rendering), Cobra för CLI och validator för kontraktsvalidering. fileciteturn77file14L1-L1  

### Build/test-skript, CI och teststrategi i repot

Det finns en enkel `Makefile` med `fmt`, `vet`, `test`, `build`, `verify`, men “lint” är uttryckligen “No linter configured”. fileciteturn77file3L1-L1  

Testerna är överlag bra för ett litet repo: det finns CLI-tester för exitkoder och completion, config precedence, samt TUI-integrationstest som simulerar tool-call-livscykel och assistant-text. fileciteturn78file3L1-L1  

Jag ser däremot ingen tydlig CI/CD-konfiguration i repot (t.ex. GitHub Actions) i materialet jag kunde verifiera via connectorn; det bör därför betraktas som “ospecificerat/ej etablerat” snarare än att jag antar att det finns. (Om CI finns kan den ligga utanför den del av repot jag kunde triangulera via sök, men jag ser inga belägg i resultaten.) fileciteturn77file3L1-L1  

### Agent-loop, felhantering och extensibilitet

Agent-loopen (`internal/agent/loop.go`) är eventdriven och streamar via kanal: den bygger en `providers.Request` med `SystemPrompt`, `Messages` (history snapshot), `Tools` (definitions) och `ToolResults` (från tidigare iterationer i samma turn). Den har dessutom policy för timeouts/retries och max antal tool-iterationer. fileciteturn78file0L1-L1 fileciteturn78file1L1-L1  

Tool-systemet är i dagsläget en intern registry med namn+description+Run(input string) och concurrency-safe register/list/get. Extensibiliteten är *enkel att förstå*, men saknar plugin-protokoll eller externa tool-processer; “extensibility point” är i praktiken att lägga fler `registry.Register(...)` i factoryn. fileciteturn85file0L1-L1 fileciteturn41file0L1-L1  

Provider-lagret har en tydlig “Stream contract” och normaliserar streams via `EnforceStreamContract` (tvingar terminal event + close). Det är bra grund för robust UI. fileciteturn87file1L1-L1  

OpenAI-adaptern implementerar HTTP streaming (SSE) och klassar felstatusar (401/403 auth, 429 rate-limit etc). Det är välstrukturerat för ett litet repo. fileciteturn77file15L1-L1  

Anthropic-adaptern är däremot inte en riktig nätverksadapter (den delegaterar till mock-provider) samtidigt som den kräver API-nyckel och exponerar `BaseURL` i options. Ur produktperspektiv blir det en “överraskning” för användaren. fileciteturn81file0L1-L1  

## Brister och risker

Jag grupperar bristerna i “funktionella” och “visuella/UX”, och jag refererar till fil/linje där det är praktiskt.

### Fel- och hjälptexter som inte hjälper användaren att lyckas

Valideringssystemet rapporterar fel som `validation failed: timeout(duration_gt_zero)` och bygger dessa av struct-fältnamn + validator-taggar. Det är korrekt för utvecklare, men dåligt för CLI-användare eftersom det inte kopplas till flaggnamn och saknar exempel. Jag ser detta i `internal/cli/validation/decoder.go` runt felrenderingen (t.ex. där `validation failed:` byggs och där `fmt.Sprintf("%s(%s)"...)` används). fileciteturn79file0L1-L1  

Dessutom avgör CLI:n “usage error” via substring-matchning i `isUsageError()` (t.ex. “unknown command”, “unknown flag”, “validation failed”, “decode input”). Det är skört och riskerar fel exitkod om feltexter ändras (eller om ett annat fel råkar innehålla samma substring). Jag ser detta i `cmd/codegentic/main.go` runt `func isUsageError(err error) bool` (min linjeräkning: ca rad 118–127). fileciteturn77file0L1-L1  

### Provider-lagret är ojämnt och kan ge falsk “multi-provider”-känsla

Anthropic-providern (`internal/providers/anthropic/provider.go`) bygger en “scaffold” men delegaterar till mock-provider (`delegate: mockprovider.NewProvider(delay)`) och använder inte `baseURL` alls (min linjeräkning: typfält runt rad 26 och init runt rad 40). Det innebär att “anthropic”-valet riskerar att se ut som en riktig provider men ge mock-beteende. fileciteturn81file0L1-L1  

OpenAI-adaptern använder Chat Completions (`/v1/chat/completions`) och SSE. Den fungerar, men är en plattformsmässig risk på sikt eftersom OpenAI tydligt styr utvecklare mot Responses API som “framtidsriktning” och har ett tydligt migreringsspår. Jag skulle i alla fall designa ett providerskikt som kan stödja båda wire-formaten. citeturn3search1turn3search5  

### Tool-scheman saknar struktur (försvårar robust tool calling)

Provider-kontraktet för tools består av `Name` och `Description` och saknar parameter-schema. fileciteturn87file0L1-L1  

Det syns extra tydligt i OpenAI-typerna: när verktyg inkluderas sätts `Parameters` till ett tomt “object” utan `properties`, vilket gör att tool-calling blir ett “best effort” där modellen i praktiken måste gissa argumentformat. Jag ser detta i `internal/providers/openai/types.go` där `Parameters` fylls med `{ Type: "object", Properties: map[...]{} }` (min linjeräkning: ca rad 173–181 i funktionen som bygger tools-listan). fileciteturn77file17L1-L1  

Samma område är också där jag skulle koppla in “Structured Outputs”/strikt JSON-schema i framtiden om målet är ett säkrare verktygssystem. citeturn3search5  

### Begränsad extensibilitet: ingen plugin-/MCP-liknande modell

Tool-registry är intern och “hårdkodad” via `DefaultToolRegistryFactory` som i dagsläget bara registrerar `EchoTool`. fileciteturn41file0L1-L1  

Det betyder att:
- Det finns ingen tydlig väg för användare att lägga till egna verktyg utan att forka/bygga om.
- Det finns ingen process-isolering (verktyg kör i samma process som agenten).
- Det finns inget standardiserat protokoll för “skills”.

Här ligger en tydlig produktlucka om ambitionen är att bli en agentisk coding-CLI snarare än en TUI-demo.

### TUI är stark men saknar “arbetsyta”-funktioner för agentik i större jobb

Jag uppfattar TUI:n som genomarbetad visuellt: theme-API, header med statuschip, chat med markdown-rendering, sidopanel med runtime/tools/keys, shortcuts overlay och sparad UI-state per session. fileciteturn82file0L1-L1 fileciteturn83file0L1-L1 fileciteturn84file0L1-L1 fileciteturn77file7L1-L1  

Men det finns absoluta luckor relativt moderna agent-CLI-mönster:
- Ingen “job queue” eller multipla parallella tasks/agents i UI (allt är en ström).
- Ingen filträds-/diff-preview-yta eller interaktiv “worktree”-vy (centralt för coding-agenter).
- Ingen progressbar-mekanik för långkörande delsteg.

Dessa brister blir särskilt tydliga när jag jämför med etablerade byggstenar i terminal-UI-världen (träd och progress). citeturn5search0turn5search2  

### Dokumentationsdrift: vissa docs har inte samma verklighetsbild som koden

`AGENT-LOOP.md` beskriver en äldre eller alternativ plan (bl.a. äldre API-föreställningar). Samtidigt visar `SESSION_SUMMARY.md` att flera “next steps” redan är implementerade (persist UI state, mouse interaction), vilket tyder på att dokumenten är delvis efter i förhållande till koden. fileciteturn77file6L1-L1 fileciteturn77file4L1-L1  

## Best practices från relevanta verktyg

### Crush

Crush framstår som en “industrial grade” agentisk coding-CLI med tre särskilt relevanta mönster för din målbild:

- **Multi-model och provider-flex:** kunna byta modell mid-session och stödja OpenAI/Anthropic-kompatibla API:er. citeturn4view0  
- **Session-baserat arbetssätt:** flera work sessions och kontext per projekt. citeturn4view0  
- **Extensibilitet via MCP:** Crush lyfter explicit att den kan utökas via MCP:er över `http`, `stdio`, `sse` — i praktiken en plugin-/tool-protokoll-idé som löser “hur får jag in fler verktyg” utan att återkompilera. citeturn4view0  

Översatt till ditt repo: du har redan agent-loop och tool-registry, men saknar protokoll-/plugin-lager. Crush visar att “extensible via MCP” är ett konkret, etablerat svar på denna lucka. citeturn4view0  

### gum

gum är relevant som UX-byggsten även om det är för shell scripts: den visar vilka interaktiva primitives som gör CLI-verktyg “glamorösa” utan att bygga full TUI.

Jag ser särskilt tre “patterns” att ta med:

- **Spinners runt långkörande steg** (`gum spin`) med möjlighet att visa output och olika spinner-typer. citeturn15view0  
- **Interaktiva val / fuzzy filtering** (`gum choose`, `gum filter`) inklusive multi-select och keybindings. citeturn15view1  
- **Konsekvent customization via flags + environment variables**, vilket gör att samma UI-komponenter kan tematiseras i CI, i dotfiles och i olika shells. citeturn15view2  

Översatt: i ditt repo finns redan en theme-modell i Go (lipgloss), men du saknar en “konfigurerbar UX-policy” på CLI-nivå (t.ex. `--no-color`, `--compact`, `--json`, `--auto-approve`, `--yes`). gum visar att “everything is a command + flags + env” är en robust mental modell. citeturn15view2  

### LangChain Deep Agents CLI

Deep Agents CLI är nästan en blueprint för vad som saknas i ditt repo när man vill bli en “riktig” agentisk coding-CLI:

- **Built-in tools**: `read_file`, `write_file`, `edit_file`, `grep`, `shell`, `web_search`, `fetch_url`, samt `task` för subagents. citeturn16view0  
- **Human-in-the-loop**: “potentiellt destruktiva operationer” kräver godkännande, med möjlighet att köra `--auto-approve`. citeturn16view2  
- **Skills**: ett koncept för att utöka agenten med “custom expertise and instructions stored in skill directories”. citeturn16view0  

Översatt: din agent-loop har tool-iteration och timeouts redan. Skillnaden är att verktyg saknar “permissions/approval gates” och att det inte finns ett “skills”-lager som är filsystembaserat och användarredigerbart. citeturn16view0turn16view2  

### Textual och Rich (terminal-UI mönster)

Även om Textual och Rich är Python-ramverk är deras UI-mönster direkt relevanta:

- **Träd som primitiv** för att navigera projekt, filer, “plans”, patchar. Textual har både Tree-widget och DirectoryTree med filtering extensibility. citeturn5search0turn5search1  
- **Progress display** som standardiserad komponent för långkörande tasks, gärna flera parallella tasks. citeturn5search2  
- **Tree renderable** i Rich som visar hur ett träd kan representeras även i enklare renderingsmodeller. citeturn5search4  

Poängen för Go: du har redan en sidopanel och statusfält, så nästa steg är att ge samma sorts “arbetsyte-widgets” som träd/progress/jobblista – bara i Bubble Tea-ekosystemets motsvarigheter.

## Målbild: multi-agent-CLI och UI/UX-överhalning

### Föreslagna specialiserade CLI-agenter

Jag skulle införa 4 agenter (plus en orkestrator) som var och en har en tydlig roll, tydliga verktyg/behörigheter och ett standardiserat IO-kontrakt.

**Orkestrator: “Conductor”**  
Ansvar: tar emot användarens mål, väljer agent(er), håller samman plan och status, ansvarar för approvals och policy (t.ex. auto-approve).  
Input: användartext + konfig (session, policy).  
Output: en event-ström med: plan, delresultat, diff-preview, approvals, final summary.

**Agent 1: “RepoScout” (analys & kontext)**  
Ansvar: läsa repo, bygga kontext, hitta relevanta filer, sammanfatta arkitektur och risker.  
Tools/permissions: read-only filverktyg (`ls`, `read_file`, `grep/glob`) + ev web fetch (om aktiverat).  
Prompt-template (kort):  
- System: “Du är RepoScout. Bara fakta från repo. Returnera: (a) relevanta filer, (b) fynd, (c) risker, (d) förslag.”  
- User: “Analysera [mål] i [repo/path]. Prioritera [områden].”  
I/O: returnerar strukturerad “Context Pack” (filer + utdrag + tolkning).

**Agent 2: “PatchSmith” (förändringar/diffar)**  
Ansvar: föreslå konkreta kodändringar i diff-format, små commitbara steg.  
Tools/permissions: `edit_file` + “diff preview” generator + test-run (om godkänt).  
Prompt-template:  
- System: “Du får bara ändra filer som är explicit godkända. Leverera Git-style patch och motivering.”  
- User: “Implementera [feature]. Respektera constraints.”  
I/O: `{files_changed, patch, rationale, risks, rollback}`.

**Agent 3: “Verifier” (kvalitet/CI/test)**  
Ansvar: köra tester, identifiera regressionsrisk, förbättra testfall, uppdatera CI.  
Tools/permissions: `shell` (kräver approve) + `read_file` + `write_file` för CI config.  
Prompt-template:  
- System: “Kör minsta verifieringspipeline. Rapporterar: grönt/rött, logg, rekommenderade åtgärder.”  
I/O: `{commands_run, results, failures, suggested_fixes}`.

**Agent 4: “UXPilot” (TUI/CLI-UX)**  
Ansvar: förbättra interaktion, layout, statusdashboard, kommandoflöden (init/config/theme), och föreslå copy/strings.  
Tools/permissions: read-only på kod + “design notes”, senare `edit_file` efter approve.  
Prompt-template:  
- System: “Du är UX för terminal. Designa beteenden och textcopy. Minimera friktion.”  
I/O: `{mockups, strings, keybindings, component_map}`.

Det här matchar Deep Agents-mönster (subagents + tasks + approvals) och är en naturlig generalisering av din befintliga agent-loop. citeturn16view0turn16view2  

### Orkestrator + kommunikation

Jag skulle använda en intern pub/sub-eventbus i Go (kan vara in-memory) där:
- Orkestrator publicerar “work items” (plansteg) och tar emot agent-events.
- Agenter publicerar status (thinking/running/done), artefakter (patch, plan) och requests (approval-needed).

Det är samma grundidé som din nuvarande eventström i agent-loop, men upplyft till “flera streams / flera agents”.

**Mermaid-diagram (agentinteraktion)**

```mermaid
flowchart LR
  U[User] --> O[Orchestrator / Conductor]
  O --> S[RepoScout]
  O --> P[PatchSmith]
  O --> V[Verifier]
  O --> X[UXPilot]

  S --> O
  P --> O
  V --> O
  X --> O

  O --> A{Approval Gate}
  A -->|Approved| Exec[Tool Exec: edit/shell/write]
  A -->|Denied| O

  Exec --> O
  O --> UI[TUI Dashboard + Chat Stream]
```

### Failure modes och mitigering

Jag ser fem typiska failure modes som bör byggas in tidigt:

- **Tool-loopar som spårar ur**: du har redan `MaxToolIterations` i policy; jag skulle höja signaleringen i UI (“stoppad p.g.a. loop”) och logga den som en incident i sessionen. fileciteturn78file1L1-L1  
- **Destruktiva åtgärder utan kontroll**: inför “approval gates” för `write/edit/shell` (Deep Agents-modellen) och en tydlig `--auto-approve`-flag som är *off* som default. citeturn16view2  
- **Prompt injection via filinnehåll / output**: isolera tool-output (t.ex. trunkera, spara som “artifact files”, rendera safe). (Jag håller det här på principnivå eftersom repo ännu inte har fil-verktyg, men arkitekturen bör förbereda det.)  
- **Provider timeouts/rate-limits**: du har redan retry/backoff; jag skulle lägga en UI-komponent som visar retry-count + remaining backoff, inspirerat av progress-mönster. citeturn5search2  
- **Konfigurationsdrift**: tydlig “provider status”-ruta (nyckel hittad/ej hittad, baseURL), plus “doctor”-kommando.

### UI/UX-överhalning: konkret målbild

#### ASCII-banners och tonalitet

Jag skulle lägga en kort banner i start (inte varje render-frame), plus en “session header” som redan finns.

Exempel (ANSI/ASCII-mockup):

```text
   ____          _                         _   _      
  / ___|___   __| | ___  __ _  ___ _ __   | |_(_) ___ 
 | |   / _ \ / _` |/ _ \/ _` |/ _ \ '_ \  | __| |/ __|
 | |__| (_) | (_| |  __/ (_| |  __/ | | | | |_| | (__ 
  \____\___/ \__,_|\___|\__, |\___|_| |_|  \__|_|\___|
                         |___/                        
  Session: default-session • Provider: openai • Model: gpt-4o-mini
```

#### Spinners, progress bars, live previews, träd, dashboard

Jag skulle införa följande UI-komponenter:

- **Agent Status Dashboard** (sidopanel): varje agent med state + senaste event + tidsåtgång.  
- **Job Queue**: en lista över plansteg (todo/in progress/done), inspirerat av “task planning and tracking”. citeturn16view0  
- **Progress bars** för långkörande operations (t.ex. testkörning, grep över repo), inspirerat av Rich progress. citeturn5search2  
- **Interaktivt träd** för filer/artefakter i sessionen (t.ex. “changed files”, “patches”, “plans”), inspirerat av Textual Tree/DirectoryTree. citeturn5search0turn5search1  
- **Live preview**: diff/patch i en “viewer”-panel (även i compact mode).  

#### Kodsnuttar (Go samt Rich/Textual-ekvivalenter)

**Go (Bubble Tea/Lipgloss) – enkel progressindikator som event-widget**  
*(illustrativt: jag beskriver hur jag skulle använda det i din befintliga `Model.onActivityTick` + `View`, inte exakt API-beroenden)*

```go
// Pseudokod: rendera en enkel progressrad i sidopanelen
func renderProgress(label string, done, total int) string {
    if total <= 0 { total = 1 }
    pct := float64(done) / float64(total)
    // enkel bar: 20 tecken
    filled := int(pct * 20)
    bar := strings.Repeat("█", filled) + strings.Repeat("░", 20-filled)
    return fmt.Sprintf("%s [%s] %3.0f%%", label, bar, pct*100)
}
```

**Python (Rich) – progress med flera tasks** (mönstret du kan “översätta” till Go-widget) citeturn5search2

```python
from rich.progress import track

for _ in track(range(100), description="Running tests..."):
    pass
```

**Python (Textual) – Tree-widget för artefakter** citeturn5search0

```python
from textual.app import App, ComposeResult
from textual.widgets import Tree

class ArtifactTree(App):
    def compose(self) -> ComposeResult:
        tree = Tree("Session")
        tree.root.expand()
        files = tree.root.add("Changed files", expand=True)
        files.add_leaf("cmd/codegentic/main.go")
        yield tree
```

#### UI-komponenter → filer att ändra i repot

| UI-komponent | Primär implementation | Kommentar |
|---|---|---|
| Banner (start splash) | `internal/tui/model.go` + ny `components/banner.go` | Renderas en gång eller vid `initMsg` fileciteturn82file0L1-L1 |
| Header statuschip | `internal/tui/components/header.go` | Utöka meta med agent-count/queue fileciteturn77file10L1-L1 |
| Job queue / todos | `internal/tui/view.go` (sidebarSections) | Ny “TASKS”-sektion i sidebar fileciteturn77file11L1-L1 |
| Progress bars | `internal/tui/model.go` (state) + `view.go` | Renderas i sidebar, uppdateras av tick fileciteturn82file0L1-L1 |
| Diff/preview panel | `internal/tui/view.go` + ny component | Kräver artefaktlager i orchestrator |
| Theme variants | `internal/tui/styles/theme.go` + config | Låt config välja palette/kontrast fileciteturn83file0L1-L1 |

## Implementationsplan och leveranser

### Stegvis plan med insatsestimat och tidsbild

Jag skulle göra detta i 4 faser för att hålla risk och scope kontrollerat.

**Fas A: Stabilisering och tydlig UX för dagens beteende** (insats: låg–medium, ~1–3 dagar)  
- Förbättra valideringsfel: mappa till flaggnamn, visa exempel, och föreslå “Use --help”. Detta ersätter “tag-baserade” fel som `duration_gt_zero` med användartext. fileciteturn79file0L1-L1  
- Byt ut skör `isUsageError`-heuristik mot mer strukturerad felklassificering (t.ex. egna feltyper för usage). fileciteturn77file0L1-L1  
- Synka docs: uppdatera/arkivera `AGENT-LOOP.md` och `SESSION_SUMMARY.md` så att de matchar nuvarande kodläge. fileciteturn77file6L1-L1 fileciteturn77file4L1-L1  

**Fas B: Tool/Skill-plattform med approvals** (insats: medium–hög, ~4–8 dagar)  
- Inför tool permissions (read/write/shell/net) + approval gate i runtime.  
- Inför “skills”-katalog som laddas dynamiskt (lokalt per repo + per användare), inspirerat av Deep Agents “skills directories”. citeturn16view0  
- Lägg till `--auto-approve` och en tydlig UI-indikator när den är aktiv. citeturn16view2  

**Fas C: Multi-agent orkestrering** (insats: hög, ~1–2 veckor)  
- Orkestrator + 3–4 subagents enligt målbild.  
- Pub/sub internt (kan börja in-memory) och UI-dashboard per agent.  
- Felhantering: timeouts, cancellation, partial failures.

**Fas D: UI/UX-arbetsyta** (insats: medium–hög, ~1 vecka)  
- Job queue + progress bars + live previews + träd för artefakter. citeturn5search0turn5search2  
- Tema-variants och “compact mode” via config (gum-inspirerad customization). citeturn15view2  

### Teststrategi och CI/CD-förändringar

Jag skulle behålla den befintliga teststilen (Go `testing`) och lägga till:

- **Kontrakttester** för tool permissions + approvals (allowed/denied paths).  
- **Integrationstester** som simulerar multi-agent events (likt nuvarande TUI integration test men med fler streams). fileciteturn78file3L1-L1  
- **Golden tests** för UI-rendering av sidebar-sektioner (stabilitet i layout).  

CI/CD: eftersom Makefile redan har `verify`, skulle jag lägga till en CI-pipeline som kör `make verify` på push/PR. (Jag noterar att CI inte är bekräftat i repot i nuläget, så det här är en föreslagen addition snarare än en ändring av befintligt.) fileciteturn77file3L1-L1  

### Konkret leveranslista (PR:er, moduler, tester, docs, demos)

Jag skulle paketera arbetet i tydliga PR:er:

- **PR 1: CLI error UX**  
  - Ny felrendering (flagghjälp + exempel)  
  - Refaktor av `isUsageError`  
  - Uppdaterade CLI-tester för feltexter/exitkoder  
  fileciteturn77file0L1-L1 fileciteturn79file0L1-L1  

- **PR 2: Provider parity + tydlig status**  
  - Antingen riktig Anthropic-implementation eller tydlig “anthropic=mock-backed” kommunikation i `config show`/help/copy.  
  fileciteturn81file0L1-L1  

- **PR 3: Tool permissions + approvals + auto-approve**  
  - Utökad tool-kontraktmodell (permissions)  
  - Approval gate + UI-indikator  
  - Tester och docs (särskilt “säkra operationer”)  
  citeturn16view2  

- **PR 4: Skills system**  
  - `~/.codegentic/skills` + `./.codegentic/skills` (exempel)  
  - Loader + registry mapping  
  - Demo-skill: “commit message generator” eller “repo summary”  

- **PR 5: Multi-agent orchestrator + dashboard**  
  - Orchestrator + RepoScout/PatchSmith/Verifier/UXPilot  
  - Sidebar statusdashboard (per agent)  
  - Demo-scenarier:  
    - “Analysera repo och föreslå refaktor”  
    - “Skapa patch + kör tests”  
    - “Uppdatera README + config show”  

- **PR 6: UI workspace widgets**  
  - Träd/artefakter, progress, job queue, live preview  
  citeturn5search0turn5search2  

### Flowchart för ett typiskt “agentiskt” arbetsflöde

```text
[User task]
   |
   v
[Orchestrator: plan + route]
   |
   +--> [RepoScout: context pack] ----+
   |                                  |
   +--> [PatchSmith: propose diff] ---+--> [Approval Gate] --> (approved?) --> [Apply edits]
   |                                                          |
   |                                                          +--> [Verifier: tests/build] --> [Results]
   |
   v
[Final summary + next actions]
```

