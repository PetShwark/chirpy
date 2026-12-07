package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync/atomic"

	"github.com/joho/godotenv"

	"github.com/PetShwark/chirpy/internal/database"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	dbQueries      *database.Queries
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

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) error {
	response, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	w.Write(response)
	return nil
}

func respondWithError(w http.ResponseWriter, code int, msg string) error {
	return respondWithJSON(w, code, map[string]string{"error": msg})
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
	chirpBody := params.Body
	if len(chirpBody) > 140 {
		respondWithError(w, 400, "Chirp is too long")
		return
	}

	// Clean the chirp
	var resultChirpWords []string
	chirpWords := strings.SplitSeq(chirpBody, " ")
	for word := range chirpWords {
		switch strings.ToLower(word) {
		case "kerfuffle", "sharbert", "fornax":
			resultChirpWords = append(resultChirpWords, "****")
		default:
			resultChirpWords = append(resultChirpWords, word)
		}
	}
	cleanChirp := strings.Join(resultChirpWords, " ")

	// Chirp OK
	respondWithJSON(w, 200, map[string]string{"cleaned_body": cleanChirp})
}

func main() {
	var apiConf apiConfig
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		fmt.Printf("Unable to open DB")
		return
	}
	apiConf.dbQueries = database.New(db)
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
