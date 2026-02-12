package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// Server is the HTTP server.
type Server struct {
	router         *http.ServeMux
	kubeviewClient KubeviewClient
	graphClient    GraphClient
	processor      Processor
}

// NewServer creates a new HTTP server.
func NewServer(kc KubeviewClient, gc GraphClient, p Processor) *Server {
	s := &Server{
		router:         http.NewServeMux(),
		kubeviewClient: kc,
		graphClient:    gc,
		processor:      p,
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.router.HandleFunc("/health", s.handleHealth())
	s.router.HandleFunc("/refresh", s.handleRefresh())
}

func (s *Server) handleHealth() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, kubeviewHealth := s.kubeviewClient.ListNamespaces(r.Context())
		graphHealth := s.graphClient.Ping(r.Context())

		status := http.StatusOK
		response := make(map[string]string)

		if kubeviewHealth != nil {
			status = http.StatusServiceUnavailable
			response["kubeview"] = "unavailable"
		} else {
			response["kubeview"] = "ok"
		}

		if graphHealth != nil {
			status = http.StatusServiceUnavailable
			response["graph_db"] = "unavailable"
		} else {
			response["graph_db"] = "ok"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		err := json.NewEncoder(w).Encode(response)
		if err != nil {
			slog.Error("failed to encode response", "err", err)
			return
		}
	}
}

func (s *Server) handleRefresh() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		go func() {
			if err := s.processor.InitialSync(context.Background()); err != nil {
				// Log the error, but don't block the response
				slog.Error("error during refresh sync:", "err", err)
				return
			}
		}()
		w.WriteHeader(http.StatusAccepted)
	}
}
