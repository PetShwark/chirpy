package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
)

type apiConfig struct {
	fileserverHits atomic.Int32
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) metricsHandler(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	bodyFormat := `<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`
	body := fmt.Sprintf(bodyFormat, cfg.fileserverHits.Load())
	w.Write([]byte(body))
}

func (cfg *apiConfig) resetMetricsHandler(w http.ResponseWriter, req *http.Request) {
	cfg.fileserverHits.Store(0)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(""))
}

func respondWithError(w http.ResponseWriter, code int, msg string) {
	// Response is always JSON
	w.Header().Set("Content-Type", "application/json")
	// Error message response structure
	type errorVal struct {
		Error string `json:"error"`
	}
	errorJson := errorVal{
		Error: msg,
	}
	errBody, _ := json.Marshal(errorJson)
	w.WriteHeader(code)
	w.Write(errBody)
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	// Response is always JSON
	w.Header().Set("Content-Type", "application/json")
	rBody, _ := json.Marshal(payload)
	w.WriteHeader(code)
	w.Write(rBody)
}

func chirpValidateHandler(w http.ResponseWriter, req *http.Request) {
	// Request body structure
	type parameters struct {
		Body string `json:"body"`
	}

	// Decode request body and respond with error if incorrect
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 500, "Bad response body format")
		return
	}

	// Check length of chirp
	if len(params.Body) > 140 {
		respondWithError(w, 400, "Chirp is too long")
		return
	}

	// Chirp OK
	type returnVal struct {
		Valid bool `json:"valid"`
	}
	respBody := returnVal{
		Valid: true,
	}
	respondWithJSON(w, 200, respBody)
}

func main() {
	var apiConf apiConfig
	serverMux := http.NewServeMux()
	fileServer := http.FileServer(http.Dir("."))
	serverMux.Handle("/app/", http.StripPrefix("/app/", apiConf.middlewareMetricsInc(fileServer)))
	serverMux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	serverMux.HandleFunc("GET /admin/metrics", apiConf.metricsHandler)
	serverMux.HandleFunc("POST /admin/reset", apiConf.resetMetricsHandler)
	serverMux.HandleFunc("POST /api/validate_chirp", chirpValidateHandler)
	server := http.Server{
		Handler: serverMux,
		Addr:    ":8080",
	}
	server.ListenAndServe()
}
