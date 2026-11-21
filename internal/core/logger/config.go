package core_logger

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Level        string `envconfig:"LEVEL" default:"DEBUG"`
	Folder       string `envconfig:"FOLDER" default:"./out/logs"`
	Output       string `envconfig:"OUTPUT" default:"both"`
	Format       string `envconfig:"FORMAT" default:"console"`
	MaxFileBytes int64  `envconfig:"MAX_FILE_BYTES" default:"10485760"`
	BackupFiles  int    `envconfig:"BACKUP_FILES" default:"5"`
}

func NewConfig() (Config, error) {
	var config Config

	if err := envconfig.Process("LOGGER", &config); err != nil {
		return Config{}, fmt.Errorf("process envconfig: %w", err)
	}
	if (config.Output != "both" && config.Output != "stdout" && config.Output != "file") || (config.Format != "console" && config.Format != "json") || config.MaxFileBytes < 1024 || config.BackupFiles < 1 || config.BackupFiles > 30 {
		return Config{}, fmt.Errorf("invalid logger output, format or rotation limits")
	}

	return config, nil
}

func NewConfigMust() Config {
	config, err := NewConfig()

	if err != nil {
		err = fmt.Errorf("get logger config: %w", err)
		panic(err)
	}

	return config
}
