# Compilation Pipeline

vibecc runs 6 phases sequentially. If any phase fails, compilation stops.

## Phase 1: Validation

**Purpose:** Catch problems in specs before generating code.

```go
// compiler.go → validate()
```

- Sends all `.vibe` content to LLM
- LLM returns JSON: `{"errors": [...], "warnings": [...]}`
- **Errors** → halt immediately, show to user
- **Warnings** → show to user, continue

The LLM is instructed to be conservative — only report genuine issues.

## Phase 2: Code Generation

**Purpose:** Turn specs into C code.

```go
// generator/generator.go → Generate() or GenerateIncremental()
```

**First run:** Full generation from specs.

**Subsequent runs:**
1. Load previous checksums from `.vibe/state.json`
2. Compute diff against current .vibe files
3. Send diff + existing C code to LLM
4. LLM produces targeted modifications

LLM returns JSON:
```json
{
  "files": {
    "main.c": "// C code...",
    "utils.h": "// header..."
  }
}
```

Files are written to `.generated/`.

## Phase 3: Inspection

**Purpose:** Let user review generated code before testing.

- **Default:** Pause and show `.generated/` location
- User presses Enter to continue or 'q' to abort
- **Skip with:** `--no-inspect`

## Phase 4: Safety Check

**Purpose:** Catch dangerous code before compilation.

```go
// compiler.go → safetyCheck()
```

LLM reviews C code for:
- Memory safety (buffer overflows, leaks, use-after-free)
- Undefined behavior
- Security vulnerabilities
- Malicious/unintended behavior

If issues found, LLM provides fixes which are applied automatically.

## Phase 5: C Compilation

**Purpose:** Build the binary.

```go
// compiler.go → compileC()
```

1. Detect compiler: `clang` → `gcc` → `cc`
2. Find all `.c` files in `.generated/` (excluding `tests/`)
3. Run: `<compiler> -o bin/program -Wall -Wextra -O2 *.c`

If compilation fails:
- Send errors to LLM
- LLM fixes the code
- Retry compilation

## Phase 6: Testing

**Purpose:** Verify the binary works as specified.

```go
// tester/tester.go → RunTests()
```

1. **Generate tests:** LLM creates test cases from specs
   ```json
   {
     "tests": [
       {"name": "add", "command": "5 + 3", "expected": "8"},
       {"name": "div_zero", "command": "10 / 0", "expected": "Error: Division by zero"}
     ]
   }
   ```

2. **Run tests:** Execute binary with each test's args, compare output

3. **On failure:** (up to 3 attempts)
   - Feed failure details to LLM
   - LLM fixes the C code
   - Recompile
   - Retest

## After Success

- Save checksums to `.vibe/state.json`
- Copy current .vibe files to `.vibe/history/`
- Print success message with binary path

## Error Handling

Each phase can fail. The compiler:
1. Prints the error
2. Exits with non-zero code
3. Does NOT clean up `.generated/` (so you can inspect failed output)
