package transport_restaurant_http

import (
	"net/http"
	"time"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/domain"
	core_logger "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/logger"
	core_http_request "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/request"
	core_http_response "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/response"
)

type CreateRestaurantRequest struct {
	Name        string  `json:"name"         validate:"required,min=3,max=100"`
	Email       string  `json:"email"        validate:"required,min=5,max=100,email"`
	City        string  `json:"city"         validate:"required,min=3,max=100"`
	Street      string  `json:"street"       validate:"required,min=3,max=100"`
	HouseNumber string  `json:"house_number" validate:"required,min=1,max=20"`
	LogoUrl     *string `json:"logo_url"     validate:"omitempty,url"`
	PhoneNumber *string `json:"phone_number" validate:"omitempty,min=10,max=15"`
}

type CreateRestaurantResponse struct {
	ID          string     `json:"string"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	City        string     `json:"city"`
	Street      string     `json:"street"`
	HouseNumber string     `json:"house_number"`
	LogoUrl     *string    `json:"logo_url"`
	IsActive    bool       `json:"is_active"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	PhoneNumber *string    `json:"phone_number"`
}

func (h *RestaurantHTTPHandler) CreateRestaurant(rw http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	log := core_logger.FromContext(ctx)
	responseHandler := core_http_response.NewResponseHandler(log, rw)

	log.Debug("invoke CreateRestaurant hadler")

	var request CreateRestaurantRequest
	if err := core_http_request.DecodeAndValidateRequest(r, &request); err != nil {
		responseHandler.ErrorResponse(err, "failed to decode and validate HTTP request")
	}

	restaurantDomain := domainFromDTO(request)

	restaurantDomain, err := h.restaurantService.CreateRestaurant(ctx, restaurantDomain)
	if err != nil {
		responseHandler.ErrorResponse(err, "failed to create restaurant domain")
		return
	}

	response := dtoFromDomain(restaurantDomain)

	responseHandler.JSONResponse(response, http.StatusCreated)
}

func domainFromDTO(dto CreateRestaurantRequest) domain.Restaurant {
	return domain.NewRestaurantUnitilized(
		dto.Name,
		dto.Email,
		dto.City,
		dto.Street,
		dto.HouseNumber,
		dto.LogoUrl,
		dto.PhoneNumber,
	)
}

func dtoFromDomain(restaurant domain.Restaurant) CreateRestaurantResponse {
	return CreateRestaurantResponse{
		ID:          restaurant.ID.String(),
		Name:        restaurant.Name,
		Email:       restaurant.Email,
		City:        restaurant.City,
		Street:      restaurant.Street,
		HouseNumber: restaurant.HouseNumber,
		LogoUrl:     restaurant.LogoUrl,
		IsActive:    restaurant.IsActive,
		ArchivedAt:  restaurant.ArchivedAt,
		CreatedAt:   restaurant.CreatedAt,
		UpdatedAt:   restaurant.UpdatedAt,
		PhoneNumber: restaurant.PhoneNumber,
	}
}
