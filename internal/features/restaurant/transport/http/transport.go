package transport_restaurant_http

import (
	"context"
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/domain"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
)

type RestaurantService interface {
	CreateRestaurant(
		ctx context.Context,
		user domain.Restaurant,
	) (domain.Restaurant, error)
}

type RestaurantHTTPHandler struct {
	restaurantService RestaurantService
}

func NewRestaurantHTTPHandler(
	restaurantService RestaurantService,
) *RestaurantHTTPHandler {
	return &RestaurantHTTPHandler{
		restaurantService: restaurantService,
	}
}

func (h *RestaurantHTTPHandler) Routes() []core_http_server.Route {
	return []core_http_server.Route{
		{
			Method:  http.MethodPost,
			Path:    "/restaurants",
			Handler: h.CreateRestaurant,
		},
	}
}
