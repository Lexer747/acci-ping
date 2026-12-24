module github.com/Lexer747/acci-ping

go 1.27

// Test dependencies
require (
	github.com/google/go-cmp v0.7.0
	golang.org/x/exp v0.0.0-20261221221335-b60be12c2001
	golang.org/x/net v0.65.0
	golang.org/x/term v0.49.0
	gotest.tools/v3 v3.5.2
	pgregory.net/rapid v1.3.0
)

require (
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261221175618-fabedb13fb02 // indirect
	golang.org/x/tools v0.54.0 // indirect
)

tool (
	golang.org/x/tools/cmd/goimports
	golang.org/x/tools/go/analysis/passes/fieldalignment/cmd/fieldalignment
)
