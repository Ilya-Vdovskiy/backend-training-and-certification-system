package domain

import (
	"fmt"
	"net/mail"
	"net/url"
	"time"

	core_errors "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/errors"
	"github.com/google/uuid"
)

type Restaurant struct {
	ID          uuid.UUID
	Name        string
	Email       string
	City        string
	Street      string
	HouseNumber string
	LogoUrl     *string
	IsActive    bool
	ArchivedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PhoneNumber *string
}

func NewRestaurant(
	id uuid.UUID,
	name string,
	email string,
	city string,
	street string,
	houseNumber string,
	logoUrl *string,
	isActive bool,
	archivedAt *time.Time,
	createdAt time.Time,
	updatedAt time.Time,
	phoneNumber *string,
) Restaurant {
	return Restaurant{
		ID:          id,
		Name:        name,
		Email:       email,
		City:        city,
		Street:      street,
		HouseNumber: houseNumber,
		LogoUrl:     logoUrl,
		IsActive:    isActive,
		ArchivedAt:  archivedAt,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
		PhoneNumber: phoneNumber,
	}
}

func NewRestaurantUnitilized(
	name string,
	email string,
	city string,
	street string,
	houseNumber string,
	logoUrl *string,
	phoneNumber *string,
) Restaurant {
	now := time.Now()
	return NewRestaurant(
		UnitilizedID,
		name,
		email,
		city,
		street,
		houseNumber,
		logoUrl,
		UnitilizedIsActive,
		nil,
		now,
		now,
		phoneNumber,
	)
}

func (r *Restaurant) Validate() error {
	fields := map[string]struct {
		value string
		min   int
		max   int
	}{
		"Name":        {r.Name, 3, 100},
		"Email":       {r.Email, 5, 100},
		"City":        {r.City, 3, 100},
		"Street":      {r.Street, 3, 100},
		"HouseNumber": {r.HouseNumber, 1, 20},
	}

	for name, field := range fields {
		if err := validateLength(name, field.value, field.min, field.max); err != nil {
			return err
		}
	}

	if _, err := mail.ParseAddress(r.Email); err != nil {
		return fmt.Errorf("invalid `Email` format: %w", core_errors.ErrInvalidArgument)
	}

	if r.LogoUrl != nil {
		if _, err := url.ParseRequestURI(*r.LogoUrl); err != nil {
			return fmt.Errorf("Photo access error: %w", core_errors.ErrInvalidArgument)
		}
	}

	if r.PhoneNumber != nil {
		if err := validateLength("PhoneNumber", *r.PhoneNumber, 10, 15); err != nil {
			return err
		}
	}

	return nil
}

func validateLength(fieldName, value string, min, max int) error {
	length := len([]rune(value))
	if length < min || length > max {
		return fmt.Errorf(
			"invalid `%s` length: %d (must be between %d and %d): %w",
			fieldName,
			length,
			min,
			max,
			core_errors.ErrInvalidArgument,
		)
	}
	return nil
}
