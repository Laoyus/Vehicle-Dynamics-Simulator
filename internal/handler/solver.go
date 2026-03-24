package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/yourusername/fsae-dynamics/internal/solver"
)

// SolverHandler handles all /solver/* routes.
type SolverHandler struct {
	registry *solver.Registry
}

func NewSolverHandler(r *solver.Registry) *SolverHandler {
	return &SolverHandler{registry: r}
}

// Routes mounts all solver sub-routes onto a chi.Router.
func (h *SolverHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.ListSolvers)
	r.Get("/{id}/schema", h.GetSchema)
	r.Post("/{id}/solve", h.RunSolver)
	r.Post("/upload", h.UploadTengoScript)
	return r
}

// ListSolvers GET /solver/ — returns all registered solvers.
// Responds with JSON; HTMX can swap a solver list partial.
func (h *SolverHandler) ListSolvers(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}

	solvers := h.registry.List()
	out := make([]item, 0, len(solvers))
	for _, s := range solvers {
		out = append(out, item{s.ID(), s.Name(), s.Description()})
	}

	writeJSON(w, http.StatusOK, out)
}

// GetSchema GET /solver/{id}/schema — returns the input schema for a solver.
func (h *SolverHandler) GetSchema(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	s, err := h.registry.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.InputSchema())
}

// RunSolver POST /solver/{id}/solve — executes a solver with supplied parameters.
func (h *SolverHandler) RunSolver(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	s, err := h.registry.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	var input solver.SolveInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	input.SolverID = id

	output, err := s.Solve(input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "solver error: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, output)
}

// UploadTengoScript POST /solver/upload — compiles and registers a user Tengo script.
func (h *SolverHandler) UploadTengoScript(w http.ResponseWriter, r *http.Request) {
	// Limit upload size to 256 KB
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)

	if err := r.ParseMultipartForm(256 * 1024); err != nil {
		writeError(w, http.StatusBadRequest, "file too large or bad form data")
		return
	}

	file, _, err := r.FormFile("script")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing 'script' file field")
		return
	}
	defer file.Close()

	buf := make([]byte, 256*1024)
	n, _ := file.Read(buf)
	scriptBytes := buf[:n]

	ts, err := solver.NewTengoSolver(scriptBytes, 5*time.Second)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tengo script: "+err.Error())
		return
	}

	h.registry.RegisterOrReplace(ts)
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "registered",
		"solver_id": ts.ID(),
	})
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
