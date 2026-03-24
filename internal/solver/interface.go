package solver

// SolveInput is the generic input contract for every solver.
// Parameters is a free-form map so both built-in and Tengo solvers
// can accept arbitrary key-value pairs from the frontend.
type SolveInput struct {
	SolverID  string                 `json:"solver_id"`
	Parameters map[string]interface{} `json:"parameters"`
}

// SolveOutput is the generic output contract.
// Results holds the computed values; Warnings surfaces non-fatal issues
// (e.g. out-of-range inputs); Metadata can carry units, timestamps, etc.
type SolveOutput struct {
	Results   map[string]interface{} `json:"results"`
	Warnings  []string               `json:"warnings,omitempty"`
	Metadata  map[string]string      `json:"metadata,omitempty"`
}

// Solver is the single interface that both built-in Go solvers and
// user-uploaded Tengo script solvers must satisfy.
type Solver interface {
	// ID returns the unique identifier for this solver (e.g. "brake_bias").
	ID() string

	// Name returns the human-readable display name.
	Name() string

	// Description returns a short explanation of what this solver computes.
	Description() string

	// InputSchema returns a JSON-Schema-like map describing expected parameters.
	// Used by the frontend to auto-generate input forms.
	InputSchema() map[string]FieldSchema

	// Solve executes the solver and returns computed outputs or an error.
	Solve(input SolveInput) (SolveOutput, error)
}

// FieldSchema describes a single input parameter for form generation.
type FieldSchema struct {
	Type        string      `json:"type"`         // "number", "string", "boolean"
	Label       string      `json:"label"`        // display label
	Unit        string      `json:"unit"`         // e.g. "kg", "mm", "m/s²"
	Description string      `json:"description"`
	Default     interface{} `json:"default,omitempty"`
	Min         *float64    `json:"min,omitempty"`
	Max         *float64    `json:"max,omitempty"`
	Required    bool        `json:"required"`
}
