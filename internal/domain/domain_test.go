package domain

import "testing"

func TestCanTransition(t *testing.T) {
	tests := []struct {
		name string
		from Status
		to   Status
		role Role
		want bool
	}{
		{"customer cancels pending", StatusPending, StatusCancelled, RoleCustomer, true},
		{"restaurant accepts pending", StatusPending, StatusAccepted, RoleRestaurant, true},
		{"courier delivers on way", StatusOnTheWay, StatusDelivered, RoleCourier, true},
		{"courier cannot deliver pending", StatusPending, StatusDelivered, RoleCourier, false},
		{"customer cannot cancel delivered", StatusDelivered, StatusCancelled, RoleCustomer, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanTransition(tt.from, tt.to, tt.role); got != tt.want {
				t.Fatalf("CanTransition() = %v, want %v", got, tt.want)
			}
		})
	}
}
