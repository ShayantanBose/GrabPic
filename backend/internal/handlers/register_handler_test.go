package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
)

type mockStore struct {
	UserStorer
	err error
	got *models.User
}

func (m *mockStore) CreateUser(_ context.Context, u *models.User) error {
	m.got = u
	return m.err
}

func TestRegister(t *testing.T) {
	const valid = `{"username":"a","email":"a@x.com","password":"password123"}`

	tests := []struct {
		name       string
		body       string
		storeErr   error
		wantStatus int
		wantCalled bool
	}{
		{"bad json", `{`, nil, 400, false},
		{"no username", `{"email":"a@x.com","password":"password123"}`, nil, 400, false},
		{"7 char password", `{"username":"a","email":"a@x.com","password":"1234567"}`, nil, 400, false},
		{"8 char password", `{"username":"a","email":"a@x.com","password":"12345678"}`, nil, 201, true},
		{"email taken", valid, store.ErrEmailExists, 409, true},
		{"username taken", valid, store.ErrUsernameExists, 409, true},
		{"store failure", valid, errors.New("db down"), 500, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockStore{err: tc.storeErr}
			h := &Handler{logger: testLogger(), userStorer: mock}
			// httptest.NewRecorder() is basically a mock ResponseWritter
			rec := httptest.NewRecorder()

			h.Register(rec, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(tc.body)))

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if called := mock.got != nil; called != tc.wantCalled {
				t.Errorf("CreateUser called = %v, want %v", called, tc.wantCalled)
			}
		})
	}
}
