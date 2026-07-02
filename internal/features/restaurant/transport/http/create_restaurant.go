package transport_restaurant_http

import (
	"encoding/json"
	"net/http"
	"time"
)

type CreateRestaurantRequest struct {
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	City        string  `json:"city"`
	Street      string  `json:"street"`
	HouseNumder string  `json:"house_number"`
	LogoUrl     *string `json:"logo_url"`
	IsActive    bool    `json:"is_active"`
	PhoneNumber *string `json:"phone_numder"`
}

type CreateRestaurantResponse struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	City        string    `json:"city"`
	Street      string    `json:"street"`
	HouseNumder string    `json:"house_number"`
	LogoUrl     *string   `json:"logo_url"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	PhoneNumber *string   `json:"phone_numder"`
}

func (h *RestaurantHTTPHandler) CreateRestaurant(rw http.ResponseWriter, r *http.Request) {
	var request CreateRestaurantRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {

	}
}
