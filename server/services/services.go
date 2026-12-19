package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/atproto"
)

type Services struct {
	ATProto *atproto.OAuth
}

func New(env *config.Env, app *laravel.App) Services {
	cfg := app.Config().App

	return Services{
		ATProto: atproto.NewOAuth(
			cfg.Name,
			cfg.URL,
			env.String("ATPROTO_OAUTH_SCOPE", "atproto transition:generic"),
			env.String("ATPROTO_OAUTH_PRIVATE_KEY"),
		),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
