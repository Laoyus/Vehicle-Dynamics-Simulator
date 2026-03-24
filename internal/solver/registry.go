package solver

import (
	"fmt"
	"sync"
)

// Registry holds all registered solvers, keyed by solver ID.
// It is safe for concurrent reads after initialization.
type Registry struct {
	mu      sync.RWMutex
	solvers map[string]Solver
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		solvers: make(map[string]Solver),
	}
}

// Register adds a solver to the registry.
// Returns an error if a solver with the same ID is already registered.
func (r *Registry) Register(s Solver) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.solvers[s.ID()]; exists {
		return fmt.Errorf("solver %q is already registered", s.ID())
	}
	r.solvers[s.ID()] = s
	return nil
}

// RegisterOrReplace adds or replaces a solver (used for user-uploaded scripts).
func (r *Registry) RegisterOrReplace(s Solver) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.solvers[s.ID()] = s
}

// Get retrieves a solver by ID.
func (r *Registry) Get(id string) (Solver, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	s, ok := r.solvers[id]
	if !ok {
		return nil, fmt.Errorf("solver %q not found", id)
	}
	return s, nil
}

// List returns all registered solvers as a slice.
func (r *Registry) List() []Solver {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Solver, 0, len(r.solvers))
	for _, s := range r.solvers {
		out = append(out, s)
	}
	return out
}

// Remove deletes a solver from the registry by ID.
func (r *Registry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.solvers, id)
}
