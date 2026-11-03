package core_http_utils

import (
	"fmt"
	"net/http"

	core_errors "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/errors"
)

func GetStrPathValue(r *http.Request, key string) (*string, error) {
	val := r.PathValue(key)

	if val == "" {
		return nil, fmt.Errorf(
			"missing path parameter %q: %w",
			key,
			core_errors.ErrInvalidArgument,
		)
	}

	return &val, nil
}
