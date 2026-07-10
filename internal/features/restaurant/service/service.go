package restaurant_service

import (
	"context"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/domain"
)

type RestaurantService struct {
	restaurantRepository RestaurantRepository
}

type RestaurantRepository interface {
	CreateRestaurant(
		ctx context.Context,
		restaurant domain.Restaurant,
	) (domain.Restaurant, error)
}

func NewRestaurantService(
	restaurantRepository RestaurantRepository,
) *RestaurantService {
	return &RestaurantService{
		restaurantRepository: restaurantRepository,
	}
}
