# Writing .vibe Files

`.vibe` files are your specifications. There's no strict syntax — write what you want the program to do.

## Format

Use whatever is clearest:
- Natural language
- Pseudocode
- Structured specs
- Markdown
- Any combination

## Example: Hello World

```
# hello.vibe

Print "Hello, World!" and exit.
```

## Example: Calculator

```
# calculator.vibe

Create a command-line calculator that:
1. Takes two numbers and an operator as arguments
2. Supports +, -, *, /
3. Handles division by zero (print "Error: Division by zero")
4. Prints the result

Example usage:
  ./calc 5 + 3   → 8
  ./calc 10 / 0  → Error: Division by zero
```

## Example: More Complex

```
# file-processor.vibe

A file processing utility that:

## Input
- Reads a text file from first argument
- If no argument, read from stdin

## Processing
- Count lines, words, and characters
- Find the longest line

## Output
Print in format:
  Lines: X
  Words: Y
  Chars: Z
  Longest: "..."

## Error Handling
- File not found → print error, exit 1
- Empty file → all counts are 0
```

## Tips

1. **Be specific about I/O** — What are the inputs? What's the output format?
2. **Include examples** — Show expected input/output pairs
3. **Mention error cases** — How should errors be handled?
4. **Keep it focused** — One program per .vibe file (or directory)

## What NOT to Include

- Implementation details (let the LLM decide)
- Specific algorithms (unless you have a preference)
- Language-specific syntax (it generates C)

## File Discovery

vibecc finds `.vibe` files by:
1. If you pass a file: uses that file
2. If you pass a directory: recursively finds all `.vibe` files
3. Skips hidden directories (`.git`, `.vibe`, `.generated`)

## Multiple Files

You can split specs across files:

```
project/
├── core.vibe       # Main functionality
├── cli.vibe        # Command-line interface
└── errors.vibe     # Error handling
```

All files are combined and sent to the LLM together.
