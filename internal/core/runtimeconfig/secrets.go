package runtimeconfig

import (
	"fmt"
	"os"
	"strings"
)

// Secret accepts an environment value or a mounted secret, never both. Error
// messages contain variable names only; secret bytes are never logged.
func Secret(name string) (string, error) {
	value, path := os.Getenv(name), os.Getenv(name+"_FILE")
	if value != "" && path != "" {
		return "", fmt.Errorf("set only one of %s and %s_FILE", name, name)
	}
	if path != "" {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
			return "", fmt.Errorf("cannot read %s_FILE", name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("cannot read %s_FILE", name)
		}
		value = strings.TrimRight(string(data), "\r\n")
	}
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("invalid %s", name)
	}
	return value, nil
}
