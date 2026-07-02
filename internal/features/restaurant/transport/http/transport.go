package transport_restaurant_http

type RestaurantService interface {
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
