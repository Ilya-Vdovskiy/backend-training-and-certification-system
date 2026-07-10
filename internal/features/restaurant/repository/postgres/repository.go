package restaurant_postgres_repository

import core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"

type RestaurantRepository struct {
	pool core_postgres_pool.Pool
}

func NewRestaurantRepository(
	pool core_postgres_pool.Pool,
) *RestaurantRepository {
	return &RestaurantRepository{
		pool: pool,
	}
}
