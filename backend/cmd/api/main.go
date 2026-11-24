package main

import (
	"app/internal/app"
	"app/internal/config"
	"app/internal/logger"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
)

func main() {
	if err := loadDotEnv(); err != nil {
		log.Fatal(err)
	}

	if err := logger.InitAppLogger(); err != nil {
		log.Fatal(err)
	}

	appLogger := logger.NewLogger(
		logger.NewLoggerConfig("./logs/app.log"),
	)

	if err := run(appLogger); err != nil {
		appLogger.Error().
			Err(err).
			Msg("application stopped with error")
		os.Exit(1)
	}
}

func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("load .env: %w", err)
}

func run(appLogger zerolog.Logger) (runErr error) {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load application config: %w", err)
	}

	startupContext, cancelStartup := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancelStartup()

	application, err := app.NewApplication(
		cfg,
		startupContext,
		appLogger,
	)
	if err != nil {
		return fmt.Errorf("create application: %w", err)
	}

	defer func() {
		if closeErr := application.Close(); closeErr != nil {
			runErr = errors.Join(runErr, closeErr)
		}
	}()

	shutdownContext, stopSignals := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stopSignals()

	if err := application.Run(shutdownContext); err != nil {
		return fmt.Errorf("run application: %w", err)
	}

	return nil
}
