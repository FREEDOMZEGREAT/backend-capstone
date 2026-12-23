package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/FREEDOMZEGREAT/backend-capstone/internal/domain"
	"github.com/FREEDOMZEGREAT/backend-capstone/internal/store"
)

type API struct {
	store   *store.Memory
	mu      sync.RWMutex
	access  map[string]string
	refresh map[string]string
	sse     sync.Map
	rateMu  sync.Mutex
	rate    map[string][]time.Time
}

func New(s *store.Memory) *API {
	return &API{
		store: s, access: make(map[string]string), refresh: make(map[string]string),
		rate: make(map[string][]time.Time),
	}
}

type errorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string, fields map[string]string) {
	writeJSON(w, status, errorBody{Error: message, Fields: fields})
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/healthcheck", a.health)
	mux.HandleFunc("POST /v1/auth/login", a.login)
	mux.HandleFunc("POST /v1/auth/refresh", a.refreshToken)
	mux.HandleFunc("GET /v1/dishes", a.listDishes)
	mux.HandleFunc("GET /v1/dishes/{id}", a.getDish)
	mux.HandleFunc("POST /v1/dishes", a.createDish)
	mux.HandleFunc("PATCH /v1/dishes/{id}", a.updateDish)
	mux.HandleFunc("POST /v1/dishes/{id}/image", a.uploadImage)
	mux.HandleFunc("POST /v1/orders", a.createOrder)
	mux.HandleFunc("GET /v1/orders", a.listOrders)
	mux.HandleFunc("GET /v1/orders/{id}", a.getOrder)
	mux.HandleFunc("PATCH /v1/orders/{id}", a.patchOrder)
	mux.HandleFunc("POST /v1/complaints", a.createComplaint)
	mux.HandleFunc("GET /v1/orders/{id}/stream", a.streamOrder)

	return a.middleware(mux)
}

func (a *API) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := fmt.Sprintf("req-%d", start.UnixNano())
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !a.allow(r) {
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded", nil)
			return
		}
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf(`{"request_id":%q,"method":%q,"path":%q,"status":500,"duration_ms":%d,"panic":"%v"}`,
					requestID, r.Method, r.URL.Path, time.Since(start).Milliseconds(), rec)
				writeError(w, http.StatusInternalServerError, "internal server error", nil)
			}
		}()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf(`{"request_id":%q,"method":%q,"path":%q,"status":%d,"duration_ms":%d}`,
			requestID, r.Method, r.URL.Path, sw.status, time.Since(start).Milliseconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (a *API) allow(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	now := time.Now()
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	window := a.rate[host]
	filtered := window[:0]
	for _, t := range window {
		if now.Sub(t) < time.Minute {
			filtered = append(filtered, t)
		}
	}
	if len(filtered) >= 250 {
		a.rate[host] = filtered
		return false
	}
	filtered = append(filtered, now)
	a.rate[host] = filtered
	return true
}

type principal struct {
	User domain.User
}

func (a *API) authenticate(r *http.Request) (principal, error) {
	authorization := r.Header.Get("Authorization")
	if !strings.HasPrefix(authorization, "Bearer ") {
		return principal{}, domain.ErrNotFound
	}
	token := strings.TrimPrefix(authorization, "Bearer ")
	a.mu.RLock()
	userID, ok := a.access[token]
	a.mu.RUnlock()
	if !ok {
		return principal{}, domain.ErrNotFound
	}
	u, err := a.store.UserByID(r.Context(), userID)
	if err != nil {
		return principal{}, err
	}
	return principal{User: u}, nil
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now().UTC()})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	u, err := a.store.UserByPhone(r.Context(), in.Phone)
	if err != nil || u.PasswordHash != in.Password {
		writeError(w, http.StatusUnauthorized, "invalid credentials", nil)
		return
	}
	access := randomToken()
	refresh := randomToken()
	a.mu.Lock()
	a.access[access] = u.ID
	a.refresh[refresh] = u.ID
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "Bearer"})
}

func (a *API) refreshToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &in); err != nil || in.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	a.mu.Lock()
	userID, ok := a.refresh[in.RefreshToken]
	if ok {
		delete(a.refresh, in.RefreshToken)
	}
	access := randomToken()
	refresh := randomToken()
	if ok {
		a.access[access] = userID
		a.refresh[refresh] = userID
	}
	a.mu.Unlock()
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid refresh token", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "Bearer"})
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("request body must contain one JSON object")
		}
		return err
	}
	return nil
}

func randomToken() string {
	now := time.Now().UnixNano()
	return fmt.Sprintf("%x", now) + "-" + fmt.Sprintf("%x", time.Now().UnixNano()*2654435761)
}

func (a *API) listDishes(w http.ResponseWriter, r *http.Request) {
	dishes := a.store.Dishes(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"data": dishes})
}

func (a *API) getDish(w http.ResponseWriter, r *http.Request) {
	d, err := a.store.DishByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "dish not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": d})
}

func (a *API) createDish(w http.ResponseWriter, r *http.Request) {
	p, err := a.requireRole(r, domain.RoleRestaurant)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	var in struct {
		Name        string `json:"name"`
		PriceSantim int64  `json:"price_santim"`
		IsFasting   bool   `json:"is_fasting"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	fields := map[string]string{}
	if in.Name == "" {
		fields["name"] = "is required"
	}
	if in.PriceSantim <= 0 {
		fields["price_santim"] = "must be positive"
	}
	if len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation failed", fields)
		return
	}
	id := fmt.Sprintf("d-%d", time.Now().UnixNano())
	d := domain.Dish{ID: id, RestaurantID: p.User.ID, Name: in.Name, PriceSantim: in.PriceSantim, IsFasting: in.IsFasting, IsAvailable: true}
	_ = a.store.CreateDish(r.Context(), d)
	w.Header().Set("Location", "/v1/dishes/"+id)
	writeJSON(w, http.StatusCreated, map[string]any{"data": d})
}

func (a *API) updateDish(w http.ResponseWriter, r *http.Request) {
	p, err := a.requireRole(r, domain.RoleRestaurant)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	d, err := a.store.DishByID(r.Context(), r.PathValue("id"))
	if err != nil || d.RestaurantID != p.User.ID {
		writeError(w, http.StatusNotFound, "dish not found", nil)
		return
	}
	var in struct {
		Name        *string `json:"name"`
		PriceSantim *int64  `json:"price_santim"`
		IsAvailable *bool   `json:"is_available"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	if in.Name != nil {
		d.Name = *in.Name
	}
	if in.PriceSantim != nil {
		if *in.PriceSantim <= 0 {
			writeError(w, 422, "validation failed", map[string]string{"price_santim": "must be positive"})
			return
		}
		d.PriceSantim = *in.PriceSantim
	}
	if in.IsAvailable != nil {
		d.IsAvailable = *in.IsAvailable
	}
	_ = a.store.UpdateDish(r.Context(), d)
	writeJSON(w, http.StatusOK, map[string]any{"data": d})
}

func (a *API) uploadImage(w http.ResponseWriter, r *http.Request) {
	p, err := a.requireRole(r, domain.RoleRestaurant)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	d, err := a.store.DishByID(r.Context(), r.PathValue("id"))
	if err != nil || d.RestaurantID != p.User.ID {
		writeError(w, http.StatusNotFound, "dish not found", nil)
		return
	}
	var in struct {
		ImageKey  string `json:"image_key"`
		ImageType string `json:"image_type"`
	}
	if err := decodeJSON(r, &in); err != nil || in.ImageKey == "" || in.ImageType == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation failed", map[string]string{"image_key": "is required", "image_type": "is required"})
		return
	}
	d.ImageKey, d.ImageType = in.ImageKey, in.ImageType
	_ = a.store.UpdateDish(r.Context(), d)
	writeJSON(w, http.StatusOK, map[string]any{"data": d})
}

func (a *API) createOrder(w http.ResponseWriter, r *http.Request) {
	p, err := a.requireRole(r, domain.RoleCustomer)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	var in struct {
		Area  string `json:"area"`
		Items []struct {
			DishID   string `json:"dish_id"`
			Quantity int    `json:"quantity"`
		} `json:"items"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(in.Area) == "" {
		fields["area"] = "is required"
	}
	if len(in.Items) == 0 {
		fields["items"] = "must contain at least one item"
	}
	var subtotal int64
	items := make([]domain.OrderItem, 0, len(in.Items))
	for i, item := range in.Items {
		if item.Quantity < 1 || item.Quantity > 20 {
			fields[fmt.Sprintf("items.%d.quantity", i)] = "must be from 1 to 20"
			continue
		}
		d, err := a.store.DishByID(r.Context(), item.DishID)
		if err != nil || !d.IsAvailable {
			fields[fmt.Sprintf("items.%d.dish_id", i)] = "unknown or unavailable dish"
			continue
		}
		subtotal += d.PriceSantim * int64(item.Quantity)
		items = append(items, domain.OrderItem{DishID: d.ID, Quantity: item.Quantity, UnitSantim: d.PriceSantim})
	}
	if len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation failed", fields)
		return
	}
	now := time.Now().UTC()
	delivery, service := int64(3000), int64(500)
	o := domain.Order{ID: fmt.Sprintf("o-%d", now.UnixNano()), UserID: p.User.ID, RestaurantID: itemsRestaurant(items, a.store), Area: in.Area,
		Status: domain.StatusPending, SubtotalSantim: subtotal, DeliverySantim: delivery, ServiceSantim: service,
		TotalSantim: subtotal + delivery + service, Items: items, CreatedAt: now, UpdatedAt: now}
	_ = a.store.CreateOrder(r.Context(), o)
	w.Header().Set("Location", "/v1/orders/"+o.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"data": o})
}

func itemsRestaurant(items []domain.OrderItem, s *store.Memory) string {
	if len(items) == 0 {
		return ""
	}
	d, err := s.DishByID(context.Background(), items[0].DishID)
	if err != nil {
		return ""
	}
	return d.RestaurantID
}

func (a *API) listOrders(w http.ResponseWriter, r *http.Request) {
	p, err := a.authenticate(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	out := make([]domain.Order, 0)
	for _, o := range a.store.Orders(r.Context()) {
		if p.User.Role == domain.RoleCustomer && o.UserID == p.User.ID ||
			p.User.Role == domain.RoleCourier && (o.CourierID == p.User.ID || o.CourierID == "") ||
			p.User.Role == domain.RoleRestaurant && o.RestaurantID == p.User.ID ||
			p.User.Role == domain.RoleOperator {
			out = append(out, o)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out, "meta": map[string]int{"total": len(out)}})
}

func (a *API) getOrder(w http.ResponseWriter, r *http.Request) {
	p, err := a.authenticate(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	o, err := a.store.OrderByID(r.Context(), r.PathValue("id"))
	if err != nil || !a.canRead(p.User, o) {
		writeError(w, http.StatusNotFound, "order not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": o})
}

func (a *API) patchOrder(w http.ResponseWriter, r *http.Request) {
	p, err := a.authenticate(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	o, err := a.store.OrderByID(r.Context(), r.PathValue("id"))
	if err != nil || !a.canRead(p.User, o) {
		writeError(w, http.StatusNotFound, "order not found", nil)
		return
	}
	var in struct {
		Status domain.Status `json:"status"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	if !domain.CanTransition(o.Status, in.Status, p.User.Role) {
		writeError(w, http.StatusUnprocessableEntity, "invalid status transition", map[string]string{"status": "transition is not permitted"})
		return
	}
	o, err = a.store.SetStatus(r.Context(), o.ID, in.Status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store failure", nil)
		return
	}
	a.sse.Range(func(key, value any) bool {
		if key.(string) == o.ID {
			select {
			case value.(chan domain.Order) <- o:
			default:
			}
		}
		return true
	})
	writeJSON(w, http.StatusOK, map[string]any{"data": o})
}

func (a *API) canRead(u domain.User, o domain.Order) bool {
	switch u.Role {
	case domain.RoleCustomer:
		return o.UserID == u.ID
	case domain.RoleCourier:
		return o.CourierID == u.ID || o.CourierID == ""
	case domain.RoleRestaurant:
		return o.RestaurantID == u.ID
	case domain.RoleOperator:
		return true
	default:
		return false
	}
}

func (a *API) createComplaint(w http.ResponseWriter, r *http.Request) {
	p, err := a.requireRole(r, domain.RoleCustomer)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	var in struct {
		OrderID string `json:"order_id"`
		Text    string `json:"text"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	o, err := a.store.OrderByID(r.Context(), in.OrderID)
	if err != nil || o.UserID != p.User.ID {
		writeError(w, http.StatusNotFound, "order not found", nil)
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		writeError(w, 422, "validation failed", map[string]string{"text": "is required"})
		return
	}
	category := "other"
	lower := strings.ToLower(in.Text)
	if strings.Contains(lower, "late") || strings.Contains(lower, "delay") {
		category = "delivery"
	}
	if strings.Contains(lower, "wrong") || strings.Contains(lower, "missing") {
		category = "order"
	}
	c := domain.Complaint{ID: fmt.Sprintf("c-%d", time.Now().UnixNano()), OrderID: o.ID, UserID: p.User.ID, Text: in.Text, Category: category, CreatedAt: time.Now().UTC()}
	_ = a.store.CreateComplaint(r.Context(), c)
	writeJSON(w, http.StatusCreated, map[string]any{"data": c})
}

func (a *API) streamOrder(w http.ResponseWriter, r *http.Request) {
	p, err := a.authenticate(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	o, err := a.store.OrderByID(r.Context(), r.PathValue("id"))
	if err != nil || !a.canRead(p.User, o) {
		writeError(w, http.StatusNotFound, "order not found", nil)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported", nil)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan domain.Order, 4)
	a.sse.Store(o.ID, ch)
	defer a.sse.Delete(o.ID)
	fmt.Fprintf(w, "data: %s\n\n", mustJSON(o))
	flusher.Flush()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case update := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", mustJSON(update))
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (a *API) requireRole(r *http.Request, role domain.Role) (principal, error) {
	p, err := a.authenticate(r)
	if err != nil {
		return principal{}, err
	}
	if p.User.Role != role {
		return principal{}, domain.ErrForbidden
	}
	return p, nil
}

func writeAuthError(w http.ResponseWriter, err error) {
	if err == domain.ErrForbidden {
		writeError(w, http.StatusForbidden, "wrong role", nil)
		return
	}
	writeError(w, http.StatusUnauthorized, "missing or invalid token", nil)
}
