package auth

import (
	"errors"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	TokenIssuer string = "chirpy-access"
)

func HashPassword(password string) (string, error) {
	resultHash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	return resultHash, err
}

func CheckPasswordHash(password, hash string) (bool, error) {
	resultBool, err := argon2id.ComparePasswordAndHash(password, hash)
	return resultBool, err
}

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	now := time.Now().UTC()
	expireTime := now.Add(expiresIn)
	token := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expireTime),
			Subject:   userID.String(),
		})
	var keyFromString = []byte(tokenSecret)
	tokenString, err := token.SignedString(keyFromString)
	return tokenString, err
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	tokenClaims := jwt.RegisteredClaims{
		Issuer: TokenIssuer,
	}
	token, err := jwt.ParseWithClaims(
		tokenString,
		&tokenClaims,
		func(token *jwt.Token) (any, error) { return []byte(tokenSecret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
	)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := token.Claims.GetSubject()
	if err != nil {
		return uuid.Nil, err
	}
	issuer, err := token.Claims.GetIssuer()
	if err != nil {
		return uuid.Nil, err
	}
	if issuer != TokenIssuer {
		return uuid.Nil, errors.New("invalid issuer")
	}
	idUUID, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, err
	}
	return idUUID, nil
}
