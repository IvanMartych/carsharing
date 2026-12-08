package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

// LoadEnvFile дополняет окружение локальным файлом. Его отсутствие допустимо в контейнере.
func LoadEnvFile(path string) error {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Ошибка парсера может содержать строку с паролем.
		return errors.New("cannot read environment file: check its format and permissions")
	}
	return nil
}
