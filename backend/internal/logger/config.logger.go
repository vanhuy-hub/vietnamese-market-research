package logger

import (
	"app/internal/utils"
	"io"
	"os"

	"gopkg.in/natefinch/lumberjack.v2"
)

type LoggerConfig struct {
	path        string
	environment string
	maxSize     int
	maxBackups  int
	maxAge      int
	compress    bool
}

const (
	development = "dev"
	production  = "prod"
)

func NewLoggerConfig(path string) LoggerConfig {
	environment := utils.GetEnv("ENVIRONMENT", "dev")

	if environment == "production" || environment == production {
		environment = production
	} else {
		environment = development
	}

	return LoggerConfig{
		path:        path,
		environment: environment,
		maxSize:     100, // megabytes
		maxBackups:  10,
		maxAge:      30, // days
		compress:    true,
	}
}

func (cf *LoggerConfig) Environment() string {
	return cf.environment
}

func (cf *LoggerConfig) MaxAge() int {
	return cf.maxAge
}

func (cf *LoggerConfig) MaxSize() int {
	return cf.maxSize
}

func (cf *LoggerConfig) MaxBackups() int {
	return cf.maxBackups
}

func (cf *LoggerConfig) IsCompress() bool {
	return cf.compress
}

func (cf *LoggerConfig) LogWriter() io.Writer {
	var writer io.Writer
	switch cf.environment {
	case development:
		writer = os.Stdout
	case production:
		writer = &lumberjack.Logger{
			Filename:   cf.path,
			MaxSize:    cf.maxSize, // megabytes
			MaxBackups: cf.maxBackups,
			MaxAge:     cf.maxAge, //days
			Compress:   cf.compress,
		}
	}
	return writer
}
