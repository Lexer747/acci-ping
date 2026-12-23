module github.com/Lexer747/acci-ping

go 1.27

// Test dependencies
require (
	github.com/google/go-cmp v0.7.0
	golang.org/x/exp v0.0.0-20260820142414-ca536658362e
	golang.org/x/net v0.59.0
	golang.org/x/term v0.46.0
	gotest.tools/v3 v3.5.2
	pgregory.net/rapid v1.3.0
)

require (
	golang.org/x/mod v0.41.0 // indirect
	golang.org/x/sync v0.23.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/telemetry v0.0.0-20260908163034-4bcc4b2ee518 // indirect
	golang.org/x/tools v0.50.0 // indirect
)

tool (
	golang.org/x/tools/cmd/goimports
	golang.org/x/tools/go/analysis/passes/fieldalignment/cmd/fieldalignment
)
