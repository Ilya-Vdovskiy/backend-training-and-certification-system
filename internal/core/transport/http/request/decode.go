package core_http_request

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	core_errors "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/errors"
	"github.com/go-playground/validator/v10"
)

type validatable interface {
	Validate() error
}

var requestValidator = validator.New()

func DecodeAndValidateRequest(r *http.Request, dest any) error {
	const maxBodyBytes = 1 << 20
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("decode json:%v %w", err, core_errors.ErrInvalidArgument)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("request must contain exactly one JSON value: %w", core_errors.ErrInvalidArgument)
	}
	if decoder.InputOffset() > maxBodyBytes {
		return fmt.Errorf("request body too large: %w", core_errors.ErrInvalidArgument)
	}

	v, ok := dest.(validatable)

	var err error

	if ok {
		err = v.Validate()
	} else {
		err = requestValidator.Struct(dest)
	}

	if err != nil {
		return fmt.Errorf("request validation: %v: %w", err, core_errors.ErrInvalidArgument)
	}

	return nil
}
