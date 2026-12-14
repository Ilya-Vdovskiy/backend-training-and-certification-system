package core_pgx_pool

import (
	"fmt"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/runtimeconfig"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Host            string        `envconfig:"HOST" required:"true"`
	Port            string        `envconfig:"PORT" default:"5432"`
	User            string        `envconfig:"USER" required:"true"`
	Password        string        `envconfig:"PASSWORD"`
	Database        string        `envconfig:"DB" required:"true"`
	SSLMode         string        `envconfig:"SSLMODE" required:"true"`
	Timeout         time.Duration `envconfig:"TIMEOUT" required:"true"`
	MaxConns        int32         `envconfig:"MAX_CONNS" default:"20"`
	MinConns        int32         `envconfig:"MIN_CONNS" default:"2"`
	MaxConnLifetime time.Duration `envconfig:"MAX_CONN_LIFETIME" default:"30m"`
	MaxConnIdleTime time.Duration `envconfig:"MAX_CONN_IDLE_TIME" default:"5m"`
}

func NewConfig() (Config, error) {
	var config Config

	if err := envconfig.Process("POSTGRES", &config); err != nil {
		return Config{}, fmt.Errorf("process envconfig db failed: %w", err)
	}
	password, err := runtimeconfig.Secret("POSTGRES_PASSWORD")
	if err != nil {
		return Config{}, err
	}
	config.Password = password
	if config.Password == "" {
		return Config{}, fmt.Errorf("POSTGRES_PASSWORD or POSTGRES_PASSWORD_FILE is required")
	}
	if config.MaxConns < 1 || config.MaxConns > 1000 || config.MinConns < 0 || config.MinConns > config.MaxConns || config.MaxConnLifetime <= 0 || config.MaxConnIdleTime <= 0 {
		return Config{}, fmt.Errorf("invalid PostgreSQL pool limits")
	}

	return config, nil
}

func NewConfigMust() Config {
	config, err := NewConfig()

	if err != nil {
		err = fmt.Errorf("get env pool config: %w", err)
		panic(err)
	}

	return config
}
