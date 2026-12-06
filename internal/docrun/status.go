package docrun

// Result statuses reported for each shell example.
const (
	statusPassed  = "passed"
	statusFailed  = "failed"
	statusSkipped = "skipped"
	statusBlocked = "blocked"
	statusTimeout = "timeout"
)

// Version is the docrun release this binary implements.
// v0.1 is the initial slice: shell examples in Markdown only.
const Version = "0.1.0"
