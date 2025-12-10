# Architecture

## Directory Structure

```
vibecc/
├── cmd/vibecc/main.go      # Entry point
├── internal/
│   ├── cli/cli.go          # Cobra CLI commands & flags
│   ├── config/config.go    # Layered configuration (viper)
│   ├── compiler/compiler.go # Main orchestrator
│   ├── llm/                # LLM provider implementations
│   │   ├── provider.go     # Interface + factory
│   │   ├── openai.go
│   │   ├── anthropic.go
│   │   ├── gemini.go
│   │   ├── cerebras.go
│   │   └── ollama.go
│   ├── vibe/               # .vibe file handling
│   │   ├── discover.go     # Find & load .vibe files
│   │   └── state.go        # State tracking & diffing
│   ├── generator/generator.go  # C code generation
│   └── tester/tester.go    # Test generation & execution
└── docs/
```

## Key Components

### 1. CLI (`internal/cli`)
- Uses **Cobra** for command parsing
- Commands: `vibecc`, `vibecc init`, `vibecc config`
- Flags: `--provider`, `--model`, `--no-inspect`, `--clean`, `--output`, `-v`

### 2. Config (`internal/config`)
- Uses **Viper** for layered config
- Merges: defaults → `~/.vibecc/config.json` → `.vibe/config.json` → env vars → CLI flags
- API keys only from environment (never stored in files)

### 3. Compiler (`internal/compiler`)
- **Orchestrates the entire pipeline**
- Calls each phase in sequence
- Handles the fix-and-retry loop for test failures

### 4. LLM Providers (`internal/llm`)
- Common `Provider` interface with `Chat()` and `ChatWithSystem()`
- Each provider implements the interface for its API
- Factory function `NewProvider()` creates the right one

### 5. Vibe (`internal/vibe`)
- `Discover()` — walks directory, finds `.vibe` files, computes checksums
- `LoadState()` / `Save()` — reads/writes `.vibe/state.json`
- `ComputeDiff()` — compares current vs previous checksums
- `SaveHistory()` — copies current .vibe files to `.vibe/history/`

### 6. Generator (`internal/generator`)
- `Generate()` — full generation from scratch
- `GenerateIncremental()` — updates based on diff
- Prompts LLM with specs, parses JSON response with filenames → content

### 7. Tester (`internal/tester`)
- `generateTests()` — asks LLM for test cases based on specs
- `runTest()` — executes binary with args, compares output
- Returns failures for the compiler to feed back to LLM

## Data Flow

```
main.go
  └→ cli.Execute()
       └→ compiler.Run()
            ├→ vibe.Discover()        # Find .vibe files
            ├→ validate()             # LLM checks specs
            ├→ vibe.LoadState()       # Check previous state
            ├→ vibe.ComputeDiff()     # What changed?
            ├→ generator.Generate()   # LLM generates C
            ├→ [inspection pause]     # User reviews
            ├→ safetyCheck()          # LLM audits code
            ├→ compileC()             # gcc/clang
            ├→ tester.RunTests()      # LLM tests + execution
            │    └→ [loop on failure]
            └→ state.Save()           # Update checksums
```

## Project State (`.vibe/`)

```
.vibe/
├── config.json     # Project-specific LLM config
├── state.json      # Checksums, last compile time, generated files list
├── history/        # Previous .vibe file contents (for diffing)
└── diffs/          # (reserved for future use)
```

This is separate from any user `.git` repository.
