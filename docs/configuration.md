# Configuration

## LLM Providers

| Provider | Models | API Key Env Var |
|----------|--------|-----------------|
| `openai` | `gpt-4o` (default), `gpt-5.1`, `gpt-5.1-codex`, `gpt-5`, `o3`, `o4-mini` | `OPENAI_API_KEY` |
| `anthropic` | `claude-sonnet-4-5-20250929` (default), `claude-opus-4-5-20251101`, `claude-haiku-4-5-20251022` | `ANTHROPIC_API_KEY` |
| `gemini` | `gemini-2.5-flash` (default), `gemini-3-pro-preview`, `gemini-2.5-pro` | `GEMINI_API_KEY` |
| `cerebras` | `llama-3.3-70b` (default), `qwen-3-32b`, `gpt-oss-120b`, `zai-glm-4.6` | `CEREBRAS_API_KEY` |
| `ollama` | `llama4:scout` (default), `llama4:maverick`, `qwen3:30b`, `gemma3`, `mistral-large-3` | (none needed) |

## Configuration Priority

Settings are merged in this order (later wins):

1. **Built-in defaults** — `openai`, `gpt-4o`
2. **Global config** — `~/.vibecc/config.json`
3. **Project config** — `.vibe/config.json`
4. **Environment variables** — `VIBECC_PROVIDER`, `VIBECC_MODEL`
5. **CLI flags** — `--provider`, `--model`

## API Keys

**Always use environment variables. Never put keys in config files.**

```bash
# Generic (works for any provider)
export VIBECC_API_KEY=your-key

# Provider-specific (takes precedence)
export OPENAI_API_KEY=sk-...
export ANTHROPIC_API_KEY=sk-ant-...
export GEMINI_API_KEY=...
export CEREBRAS_API_KEY=...
```

## Config File Format

`.vibe/config.json` or `~/.vibecc/config.json`:

```json
{
  "llm": {
    "provider": "cerebras",
    "model": "llama-3.3-70b",
    "base_url": null
  }
}
```

`base_url` is optional — use for custom endpoints or proxies.

## CLI Flags

```bash
vibecc [flags] <path>

Flags:
  --provider string   LLM provider (openai, anthropic, gemini, cerebras, ollama)
  --model string      Model name
  --config string     Config file path (default: .vibe/config.json)
  --no-inspect        Skip code inspection before testing
  --clean             Remove .generated/ and rebuild from scratch
  -o, --output        Output binary path
  -v, --verbose       Verbose output
```

## Commands

```bash
vibecc init           # Create .vibe/ directory structure
vibecc config show    # Show current configuration
vibecc config set <key> <value>  # Update project config
```

## Environment Variables

| Variable | Description |
|----------|-------------|
| `VIBECC_PROVIDER` | Default provider |
| `VIBECC_MODEL` | Default model |
| `VIBECC_API_KEY` | Generic API key |
| `VIBECC_BASE_URL` | Custom API endpoint |
