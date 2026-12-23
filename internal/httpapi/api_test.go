package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/FREEDOMZEGREAT/backend-capstone/internal/store"
)

func TestLoginAndCatalogue(t *testing.T) {
	h := New(store.NewMemory()).Handler()

	body := bytes.NewBufferString(`{"phone":"+251911111111","password":"password"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", body)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", res.Code, res.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	res = httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("catalogue status = %d", res.Code)
	}
}

func TestConcurrentReads(t *testing.T) {
	h := New(store.NewMemory()).Handler()
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != http.StatusOK {
				t.Errorf("status = %d", res.Code)
			}
		}()
	}
	wg.Wait()
}

func TestCustomerCanCreateOrder(t *testing.T) {
	h := New(store.NewMemory()).Handler()

	login := bytes.NewBufferString(`{"phone":"+251911111111","password":"password"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", login)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	var tokens map[string]string
	_ = json.Unmarshal(res.Body.Bytes(), &tokens)

	order := bytes.NewBufferString(`{"area":"Bole","items":[{"dish_id":"d2","quantity":2}]}`)
	req = httptest.NewRequest(http.MethodPost, "/v1/orders", order)
	req.Header.Set("Authorization", "Bearer "+tokens["access_token"])
	res = httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create order status = %d, body = %s", res.Code, res.Body.String())
	}
}
