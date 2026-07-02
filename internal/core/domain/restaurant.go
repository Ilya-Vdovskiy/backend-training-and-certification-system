package domain

import "time"

type Restaurant struct {
	ID          int
	Name        string
	Email       string
	City        string
	Street      string
	HouseNumder string
	LogoUrl     *string
	IsActive    bool
	ArchivedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PhoneNumber *string
}
