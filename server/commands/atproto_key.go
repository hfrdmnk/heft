package commands

import (
	"context"

	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"go.laravel.com/console"
)

// ATProtoKey prints a new signing key for ATPROTO_OAUTH_PRIVATE_KEY.
type ATProtoKey struct{}

func (*ATProtoKey) Name() string { return "atproto:key" }
func (*ATProtoKey) Description() string {
	return "Generate a P-256 key for ATPROTO_OAUTH_PRIVATE_KEY"
}

func (*ATProtoKey) Run(ctx context.Context, c *console.Console) error {
	key, err := atcrypto.GeneratePrivateKeyP256()
	if err != nil {
		return err
	}

	c.Line(key.Multibase())

	return nil
}
