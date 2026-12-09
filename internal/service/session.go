package service

import (
	"context"

	"biligo/internal/storage"
)

// SessionService persists the last-shown video list so the app restores it on
// next launch. Bound via mygo as "SessionService".
type SessionService struct{}

// SaveSession stores the session (view + params) for next launch.
func (SessionService) SaveSession(ctx context.Context, s storage.AppSession) error {
	return storage.SaveSession(s)
}

// GetSession returns the saved session; a zero value (View=="") if none.
func (SessionService) GetSession(ctx context.Context) (storage.AppSession, error) {
	return storage.LoadSession()
}
