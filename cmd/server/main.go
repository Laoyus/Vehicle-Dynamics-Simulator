package main

import (
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"

	"github.com/yourusername/fsae-dynamics/internal/handler"
	"github.com/yourusername/fsae-dynamics/internal/solver"
	"github.com/yourusername/fsae-dynamics/internal/solver/builtin"
)

func main() {
	// Load .env if present (dev convenience)
	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// --- Solver registry ---
	registry := solver.NewRegistry()

	// Register built-in solvers
	if err := registry.Register(builtin.NewBalanceBarSolver()); err != nil {
		log.Fatalf("failed to register balance_bar solver: %v", err)
	}

	// --- HTTP router ---
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	// Static files
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	// Solver API routes
	solverHandler := handler.NewSolverHandler(registry)
	r.Mount("/solver", solverHandler.Routes())

	// Root — serve index template
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "web/templates/index.html")
	})

	log.Printf("fsae-dynamics server listening on :%s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
