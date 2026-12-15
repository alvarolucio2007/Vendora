package app

import "github.com/joho/godotenv"

// LoadEnv loads environment variables from envfile using godotenv.
func LoadEnv(envfile string) error {
	return godotenv.Load(envfile)
}
