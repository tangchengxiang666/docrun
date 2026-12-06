// Package docrun runs shell examples embedded in Markdown.
//
// A fenced sh, bash, or console block with "$ " prompts is a session: docrun
// executes each command and compares the terminal output (stdout followed by
// stderr) with the lines that follow it. `#` comments between prompts are notes,
// not expected output.
// v0.1 stops there. It does not run other languages, record an interactive
// terminal, or compare a README with --help.
package docrun
