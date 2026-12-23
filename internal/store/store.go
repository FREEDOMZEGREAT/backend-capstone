package store

import (
	"context"
	"sync"
	"time"

	"github.com/FREEDOMZEGREAT/backend-capstone/internal/domain"
)

type Memory struct {
	mu         sync.RWMutex
	users      map[string]domain.User
	dishes     map[string]domain.Dish
	orders     map[string]domain.Order
	complaints map[string]domain.Complaint
}

func NewMemory() *Memory {
	s := &Memory{
		users:      make(map[string]domain.User),
		dishes:     make(map[string]domain.Dish),
		orders:     make(map[string]domain.Order),
		complaints: make(map[string]domain.Complaint),
	}
	s.users["u-customer"] = domain.User{ID: "u-customer", Phone: "+251911111111", Role: domain.RoleCustomer, PasswordHash: "password"}
	s.users["u-courier"] = domain.User{ID: "u-courier", Phone: "+251922222222", Role: domain.RoleCourier, PasswordHash: "password"}
	s.users["u-restaurant"] = domain.User{ID: "u-restaurant", Phone: "+251933333333", Role: domain.RoleRestaurant, PasswordHash: "password"}
	s.dishes["d1"] = domain.Dish{ID: "d1", RestaurantID: "u-restaurant", Name: "Doro Wat", PriceSantim: 42000, IsFasting: false, IsAvailable: true}
	s.dishes["d2"] = domain.Dish{ID: "d2", RestaurantID: "u-restaurant", Name: "Shiro", PriceSantim: 18000, IsFasting: true, IsAvailable: true}
	return s
}

func (s *Memory) UserByPhone(ctx context.Context, phone string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.users {
		if u.Phone == phone {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (s *Memory) UserByID(ctx context.Context, id string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func (s *Memory) DishByID(ctx context.Context, id string) (domain.Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.dishes[id]
	if !ok {
		return domain.Dish{}, domain.ErrNotFound
	}
	return d, nil
}

func (s *Memory) Dishes(ctx context.Context) []domain.Dish {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Dish, 0, len(s.dishes))
	for _, d := range s.dishes {
		if d.IsAvailable {
			out = append(out, d)
		}
	}
	return out
}

func (s *Memory) CreateDish(ctx context.Context, d domain.Dish) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dishes[d.ID] = d
	return nil
}

func (s *Memory) UpdateDish(ctx context.Context, d domain.Dish) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dishes[d.ID] = d
	return nil
}

func (s *Memory) CreateOrder(ctx context.Context, o domain.Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[o.ID] = o
	return nil
}

func (s *Memory) OrderByID(ctx context.Context, id string) (domain.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return domain.Order{}, domain.ErrNotFound
	}
	return o, nil
}

func (s *Memory) Orders(ctx context.Context) []domain.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Order, 0, len(s.orders))
	for _, o := range s.orders {
		out = append(out, o)
	}
	return out
}

func (s *Memory) SetStatus(ctx context.Context, id string, status domain.Status) (domain.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return domain.Order{}, domain.ErrNotFound
	}
	o.Status = status
	o.UpdatedAt = time.Now().UTC()
	s.orders[id] = o
	return o, nil
}

func (s *Memory) CreateComplaint(ctx context.Context, c domain.Complaint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.complaints[c.ID] = c
	return nil
}
