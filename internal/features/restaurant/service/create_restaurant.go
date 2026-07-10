package restaurant_service

import (
	"context"
	"fmt"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/domain"
)

func (s *RestaurantService) CreateRestaurant(
	ctx context.Context,
	restaurant domain.Restaurant,
) (domain.Restaurant, error) {
	if err := restaurant.Validate(); err != nil {
		return domain.Restaurant{}, fmt.Errorf("validate restaurant domain: %w", err)
	}

	restaurant, err := s.restaurantRepository.CreateRestaurant(ctx, restaurant)
	if err != nil {
		return domain.Restaurant{}, fmt.Errorf("create restaurant: %w", err)
	}

	return restaurant, nil
}
