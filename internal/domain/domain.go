package domain

import (
	"errors"
	"time"
)

type Role string

const (
	RoleCustomer   Role = "customer"
	RoleCourier    Role = "courier"
	RoleRestaurant Role = "restaurant"
	RoleOperator   Role = "operator"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusAccepted  Status = "accepted"
	StatusPreparing Status = "preparing"
	StatusOnTheWay  Status = "on_the_way"
	StatusDelivered Status = "delivered"
	StatusCancelled Status = "cancelled"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidTransition = errors.New("invalid status transition")
)

type User struct {
	ID           string `json:"id"`
	Phone        string `json:"phone"`
	Role         Role   `json:"role"`
	PasswordHash string `json:"-"`
}

type Dish struct {
	ID           string `json:"id"`
	RestaurantID string `json:"restaurant_id"`
	Name         string `json:"name"`
	PriceSantim  int64  `json:"price_santim"`
	IsFasting    bool   `json:"is_fasting"`
	IsAvailable  bool   `json:"is_available"`
	ImageKey     string `json:"image_key,omitempty"`
	ImageType    string `json:"image_type,omitempty"`
}

type OrderItem struct {
	DishID     string `json:"dish_id"`
	Quantity   int    `json:"quantity"`
	UnitSantim int64  `json:"unit_santim"`
}

type Order struct {
	ID             string      `json:"id"`
	UserID         string      `json:"user_id"`
	CourierID      string      `json:"courier_id,omitempty"`
	RestaurantID   string      `json:"restaurant_id"`
	Area           string      `json:"area"`
	Status         Status      `json:"status"`
	SubtotalSantim int64       `json:"subtotal_santim"`
	DeliverySantim int64       `json:"delivery_santim"`
	ServiceSantim  int64       `json:"service_santim"`
	TotalSantim    int64       `json:"total_santim"`
	Items          []OrderItem `json:"items"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

type Complaint struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"order_id"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	Category  string    `json:"category"`
	CreatedAt time.Time `json:"created_at"`
}

func CanTransition(from, to Status, role Role) bool {
	switch {
	case from == StatusPending && to == StatusCancelled && role == RoleCustomer:
		return true
	case from == StatusPending && to == StatusAccepted && role == RoleRestaurant:
		return true
	case from == StatusPending && to == StatusCancelled && role == RoleRestaurant:
		return true
	case from == StatusAccepted && to == StatusPreparing && role == RoleRestaurant:
		return true
	case from == StatusPreparing && to == StatusOnTheWay && role == RoleCourier:
		return true
	case from == StatusAccepted && to == StatusOnTheWay && role == RoleCourier:
		return true
	case from == StatusOnTheWay && to == StatusDelivered && role == RoleCourier:
		return true
	default:
		return false
	}
}
