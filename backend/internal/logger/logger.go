package logger

import (
	"os"

	"github.com/rs/zerolog"
)

func NewLogger(config LoggerConfig) zerolog.Logger {

	writer := config.LogWriter()

	log := zerolog.New(writer).
		With().
		Timestamp().
		Str("environment", config.Environment()).
		Logger()

	return log
}

func InitAppLogger() error {
	if err := os.MkdirAll("./logs", os.ModePerm); err != nil {
		return err
	}

	return nil
}
