package logger

import (
	"os"

	"github.com/sirupsen/logrus"
)

// Init инициализирует структурированный логгер
func Init(logLevelStr, logFormat string) (*logrus.Logger, error) {
	logger := logrus.New()

	// Уровень логирования
	level, err := logrus.ParseLevel(logLevelStr)
	if err != nil {
		return nil, err
	}
	logger.SetLevel(level)

	// Формат вывода
	switch logFormat {
	case "json":
		logger.SetFormatter(&logrus.JSONFormatter{
			TimestampFormat: "2006-01-02T15:04:05Z07:00",
			FieldMap: logrus.FieldMap{
				logrus.FieldKeyTime:  "@timestamp",
				logrus.FieldKeyLevel: "@level",
				logrus.FieldKeyMsg:   "@message",
			},
		})
	default:
		logger.SetFormatter(&logrus.TextFormatter{
			FullTimestamp:   true,
			TimestampFormat: "2006-01-02T15:04:05Z07:00",
			ForceColors:     true,
		})
	}

	// Вывод в stdout
	logger.SetOutput(os.Stdout)

	return logger, nil
}
