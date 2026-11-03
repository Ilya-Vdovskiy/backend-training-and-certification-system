package core_http_utils

import (
	"fmt"
	"net/http"
	"strconv"

	core_errors "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/errors"
)

func GetIntQueryParam(r *http.Request, key string) (*int, error) {
	param := r.URL.Query().Get(key)

	if param == "" {
		return nil, nil
	}

	val, err := strconv.Atoi(param)
	if err != nil {
		return nil, fmt.Errorf(
			"val='%v' bu key='%s' not valid integer: %v: %w",
			val,
			key,
			err,
			core_errors.ErrInvalidArgument,
		)
	}

	return &val, nil
}
