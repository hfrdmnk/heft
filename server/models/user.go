package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

type User struct {
	ID        int64     `json:"id"`
	DID       string    `json:"did" db:"did"`
	Handle    string    `json:"handle"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

// AuthPassword and AuthRememberToken are empty because users log in through
// their atproto account, never with a password or a remember cookie...
func (u User) AuthPassword() string {
	return ""
}

func (u User) AuthRememberToken() string {
	return ""
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
