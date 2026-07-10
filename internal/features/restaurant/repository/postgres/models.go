package restaurant_postgres_repository

import (
	"time"

	"github.com/google/uuid"
)

type RestaurantModel struct {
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
