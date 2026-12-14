package auth

import "github.com/alexedwards/argon2id"

func HashPassword(password string) (string, error) {
	resultHash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	return resultHash, err
}

func CheckPasswordHash(password, hash string) (bool, error) {
	resultBool, err := argon2id.ComparePasswordAndHash(password, hash)
	return resultBool, err
}
