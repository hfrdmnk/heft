package factories

import (
	"strings"

	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		DID:    "did:plc:" + strings.ToLower(fake.Alphanumeric(24)),
		Handle: strings.ToLower(fake.UserName()) + ".bsky.social",
	}
})
