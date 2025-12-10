# vibecc Documentation

**vibecc** is the compiler for Vibe-Oriented Programming (VOP) — a paradigm where you write specifications in `.vibe` files, and an LLM generates efficient C code that compiles to standalone binaries.

## Documentation Index

- [Architecture](./architecture.md) — How vibecc is structured
- [Pipeline](./pipeline.md) — The 6-phase compilation process
- [Configuration](./configuration.md) — LLM providers, API keys, config files
- [Writing .vibe Files](./vibe-files.md) — How to write specifications

## Quick Start

```bash
# Build
go build -o vibecc ./cmd/vibecc

# Initialize project
./vibecc init

# Set API key
export CEREBRAS_API_KEY=your-key

# Compile
./vibecc --provider cerebras examples/hello.vibe
```

## Core Concept

```
.vibe file → LLM → C code → gcc/clang → binary
     ↑                           ↓
     └── tests ← LLM ← test failures
```

The LLM validates specs, generates code, checks safety, creates tests, and fixes failures automatically.
