package restaurant_postgres_repository

import (
	"context"
	"fmt"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/domain"
)

func (r *RestaurantRepository) CreateRestaurant(
	ctx context.Context,
	restaurant domain.Restaurant,
) (domain.Restaurant, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OpTimeout())
	defer cancel()

	query := `
	INSERT INTO lmsapp.restaurants (
		name, 
		email, 
		city, 
		street, 
		house_number, 
		logo_url, 
		phone_number
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
	RETURNING id, name, email, city, street, house_number, logo_url, is_active, archived_at, created_at, updated_at, phone_number;
	`

	row := r.pool.QueryRow(
		ctx,
		query,
		restaurant.Name,
		restaurant.Email,
		restaurant.City,
		restaurant.Street,
		restaurant.HouseNumber,
		restaurant.LogoUrl,
		restaurant.PhoneNumber,
	)

	var restaurantModel RestaurantModel

	if err := row.Scan(
		&restaurantModel.ID,
		&restaurantModel.Name,
		&restaurantModel.Email,
		&restaurantModel.City,
		&restaurantModel.Street,
		&restaurantModel.HouseNumber,
		&restaurantModel.LogoUrl,
		&restaurantModel.IsActive,
		&restaurantModel.ArchivedAt,
		&restaurantModel.CreatedAt,
		&restaurantModel.UpdatedAt,
		&restaurantModel.PhoneNumber,
	); err != nil {
		return domain.Restaurant{}, fmt.Errorf("faled scan create restaurant: %w", err)
	}

	restaurantDomain := domain.NewRestaurant(
		restaurantModel.ID,
		restaurantModel.Name,
		restaurantModel.Email,
		restaurantModel.City,
		restaurantModel.Street,
		restaurantModel.HouseNumber,
		restaurantModel.LogoUrl,
		restaurantModel.IsActive,
		restaurantModel.ArchivedAt,
		restaurantModel.CreatedAt,
		restaurantModel.UpdatedAt,
		restaurantModel.PhoneNumber,
	)

	return restaurantDomain, nil
}
