package services

import (
	"context"
	"errors"
	"strings"

	"github.com/bluesky-social/indigo/atproto/syntax"
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/atproto"
)

type Services struct {
	ATProto *atproto.OAuth
	// AlphaDIDs are the only accounts that may log in during the alpha. Nil
	// lets every account in.
	AlphaDIDs []syntax.DID
}

func New(env *config.Env, app *laravel.App) Services {
	cfg := app.Config().App

	return Services{
		ATProto: atproto.NewOAuth(
			cfg.Name,
			cfg.URL,
			atproto.Scope,
			env.String("ATPROTO_OAUTH_PRIVATE_KEY"),
		),
		AlphaDIDs: alphaDIDs(env),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func alphaDIDs(env *config.Env) []syntax.DID {
	if !env.Bool("ALPHA_ENABLED") {
		return nil
	}
	env.Require("ALPHA_ALLOWED_DIDS")

	return env.Value("ALPHA_ALLOWED_DIDS", []syntax.DID{}, func(raw string) ([]syntax.DID, error) {
		var dids []syntax.DID
		for item := range strings.SplitSeq(raw, ",") {
			if item = strings.TrimSpace(item); item == "" {
				continue
			}
			did, err := syntax.ParseDID(item)
			if err != nil {
				return nil, errors.New("isn't a comma-separated list of DIDs")
			}
			dids = append(dids, did)
		}
		if len(dids) == 0 {
			return nil, errors.New("lists no DIDs")
		}

		return dids, nil
	})
}
