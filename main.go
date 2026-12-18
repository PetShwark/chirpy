package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	// "uuid"
	"github.com/google/uuid"

	"github.com/joho/godotenv"

	"github.com/PetShwark/chirpy/internal/auth"
	"github.com/PetShwark/chirpy/internal/database"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	platform       string
	secret         string
	dbQueries      *database.Queries
}

var apiConf apiConfig

type User struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Email     string    `json:"email"`
	Token     string    `json:"token"`
}

type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserId    uuid.UUID `json:"user_id"`
}

func respondWithText(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	w.Write([]byte(msg))
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) metricsHandler(w http.ResponseWriter, req *http.Request) {
	bodyFormat := `<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`
	body := fmt.Sprintf(bodyFormat, cfg.fileserverHits.Load())
	respondWithText(w, http.StatusOK, body)
}

func (cfg *apiConfig) resetMetricsHandler(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	if strings.ToLower(apiConf.platform) == "dev" {
		cfg.fileserverHits.Store(0)
		err := apiConf.dbQueries.DeleteUsers(ctx)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, err.Error())
			return
		}
		respondWithText(w, http.StatusOK, "")
		return
	} else {
		respondWithText(w, http.StatusForbidden, "Forbidden")
		return
	}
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

// func chirpValidateHandler(w http.ResponseWriter, req *http.Request) {
// 	// Request body structure
// 	type parameters struct {
// 		Body string `json:"body"`
// 	}

// 	// Decode request body and respond with error if incorrect
// 	decoder := json.NewDecoder(req.Body)
// 	params := parameters{}
// 	err := decoder.Decode(&params)
// 	if err != nil {
// 		respondWithError(w, 500, "Bad response body format")
// 		return
// 	}

// 	// Check length of chirp
// 	chirpBody := params.Body
// 	if len(chirpBody) > 140 {
// 		respondWithError(w, 400, "Chirp is too long")
// 		return
// 	}

// 	// Clean the chirp
// 	var resultChirpWords []string
// 	chirpWords := strings.SplitSeq(chirpBody, " ")
// 	for word := range chirpWords {
// 		switch strings.ToLower(word) {
// 		case "kerfuffle", "sharbert", "fornax":
// 			resultChirpWords = append(resultChirpWords, "****")
// 		default:
// 			resultChirpWords = append(resultChirpWords, word)
// 		}
// 	}
// 	cleanChirp := strings.Join(resultChirpWords, " ")

// 	// Chirp OK
// 	respondWithJSON(w, 200, map[string]string{"cleaned_body": cleanChirp})
// }

func createUserHandler(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	// Request body structure, email address
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	// Decode request body and respond with error if incorrect
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Bad request, incorrect login info given")
		return
	}

	// validate email structure
	var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(params.Email) {
		respondWithError(w, 400, "Bad request, email address malformed")
		return
	}

	passwordHash, err := auth.HashPassword(params.Password)
	if err != nil {
		respondWithError(w, 500, "Server Error, unable to process login information")
		return
	}

	// Create the new user in the database
	createUserParams := database.CreateUserParams{
		Email:          params.Email,
		HashedPassword: passwordHash,
	}
	dbUser, err := apiConf.dbQueries.CreateUser(ctx, createUserParams)
	if err != nil {
		respondWithError(w, 500, "Server Error, unable to create user record")
		return
	}

	respondWithJSON(w, 201, User{
		ID:        uuid.UUID(dbUser.ID),
		CreatedAt: dbUser.CreatedAt,
		UpdatedAt: dbUser.UpdatedAt,
		Email:     dbUser.Email,
	})
}

func createChirpHandler(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	// Request body structure
	type parameters struct {
		Body string `json:"body"`
	}

	// Decode request body and respond with error if incorrect
	decoder := json.NewDecoder(req.Body)
	params := parameters{}
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 500, "Bad request body format")
		return
	}

	// Get Bearer token from request
	bearerToken, err := auth.GetBearerToken(req.Header)
	if err != nil {
		respondWithError(w, 400, "Missing Bearer token")
		return
	}

	// Validate bearer token
	tokenUUID, err := auth.ValidateJWT(bearerToken, apiConf.secret)
	if err != nil {
		respondWithError(w, 400, "Invalid Bearer token")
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

	// Create the new user in the database
	dbChirp, err := apiConf.dbQueries.CreateChirp(
		ctx,
		database.CreateChirpParams{
			Body:   cleanChirp,
			UserID: tokenUUID,
		})
	if err != nil {
		respondWithError(w, 500, "Server Error, unable to create chirp record")
		return
	}

	// Chirp OK
	respondWithJSON(w, 201, Chirp{
		ID:        dbChirp.ID,
		CreatedAt: dbChirp.CreatedAt,
		UpdatedAt: dbChirp.UpdatedAt,
		Body:      dbChirp.Body,
		UserId:    dbChirp.UserID,
	})
}

func listChirpsHandler(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	dbChirps, err := apiConf.dbQueries.ListChirps(ctx)
	if err != nil {
		respondWithText(w, 500, "Unable to retrieve chirps")
		return
	}

	var resultChirps []Chirp
	for _, chirp := range dbChirps {
		resultChirps = append(resultChirps, Chirp{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserId:    chirp.UserID,
		})
	}

	respondWithJSON(w, 200, resultChirps)
}

func getChirpHandler(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	// Get the Chirp ID from the request
	reqChirpID := req.PathValue("chirpID")
	if len(reqChirpID) == 0 {
		respondWithText(w, http.StatusBadRequest, "No Chirp ID provided")
		return
	}

	chirpID, err := uuid.Parse(reqChirpID)
	if err != nil {
		respondWithText(w, http.StatusBadRequest, "Chirp ID parameter malformed")
		return
	}

	var resultChirp Chirp
	chirp, err := apiConf.dbQueries.GetChirp(ctx, chirpID)
	if err != nil {
		respondWithText(w, 404, "Unable to retrieve chirp")
		return
	}

	resultChirp = Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserId:    chirp.UserID,
	}
	respondWithJSON(w, 200, resultChirp)
}

func loginHandler(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	// Request body structure, email address
	type parameters struct {
		Email            string `json:"email"`
		Password         string `json:"password"`
		ExpiresInSeconds int    `json:"expires_in_seconds,omitempty"`
	}

	// Decode request body and respond with error if incorrect
	decoder := json.NewDecoder(req.Body)
	params := parameters{ExpiresInSeconds: 3600} //Default JWT expiration is 1 hour (3600 sec)
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, 400, "Bad request, incorrect login info given")
		return
	}

	// validate email structure
	var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(params.Email) {
		respondWithError(w, 400, "Bad request, email address malformed")
		return
	}

	userRec, err := apiConf.dbQueries.GetUserByEmail(ctx, params.Email)
	if err != nil {
		respondWithError(w, 400, "Bad request, user information invalid")
		return
	}
	passwordValid, err := auth.CheckPasswordHash(params.Password, userRec.HashedPassword)
	if err != nil {
		respondWithText(w, 500, "Server error, login validation")
		return
	}
	// Generate a JWT
	jwt, err := auth.MakeJWT(userRec.ID, apiConf.secret, time.Second*time.Duration(params.ExpiresInSeconds))
	if err != nil {
		respondWithText(w, 500, "Server error, unable to generate a JWT")
		return
	}
	if passwordValid {
		respondWithJSON(w, http.StatusOK, User{
			ID:        userRec.ID,
			CreatedAt: userRec.CreatedAt,
			UpdatedAt: userRec.UpdatedAt,
			Email:     userRec.Email,
			Token:     jwt,
		})
	} else {
		respondWithText(w, 401, "Incorrect name or password")
		return
	}
}

func main() {
	err := godotenv.Load()
	if err != nil {
		fmt.Printf("Unable to load project environment")
		return
	}
	// PLATFORM = dev for development
	apiConf.platform = os.Getenv("PLATFORM")
	// Get SECRET; fail if missing
	apiConf.secret = os.Getenv("SECRET")
	if apiConf.secret == "" {
		fmt.Printf("Missing SECRET from environment")
		return
	}
	// Database stuff
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		fmt.Printf("Missing DB_URL from environment")
		return
	}
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		fmt.Printf("Unable to open DB")
		return
	}
	apiConf.dbQueries = database.New(db)
	// Define endpoints and middleware stuff
	serverMux := http.NewServeMux()
	fileServer := http.FileServer(http.Dir("."))
	serverMux.Handle("/app/", http.StripPrefix("/app/", apiConf.middlewareMetricsInc(fileServer)))
	serverMux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, req *http.Request) {
		respondWithText(w, http.StatusOK, "OK")
	})
	serverMux.HandleFunc("GET /admin/metrics", apiConf.metricsHandler)
	serverMux.HandleFunc("POST /admin/reset", apiConf.resetMetricsHandler)
	// serverMux.HandleFunc("POST /api/validate_chirp", chirpValidateHandler)
	serverMux.HandleFunc("POST /api/users", createUserHandler)
	serverMux.HandleFunc("GET /api/chirps", listChirpsHandler)
	serverMux.HandleFunc("GET /api/chirps/{chirpID}", getChirpHandler)
	serverMux.HandleFunc("POST /api/chirps", createChirpHandler)
	serverMux.HandleFunc("POST /api/login", loginHandler)
	// Block and listen
	server := http.Server{
		Handler: serverMux,
		Addr:    ":8080",
	}
	server.ListenAndServe()
}
