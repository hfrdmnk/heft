package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/atprotologin"
	"app/handlers/clientmetadata"
	"app/handlers/jwks"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/oauth/client-metadata.json", clientmetadata.Show)
	route.Get("/oauth/jwks.json", jwks.Show)

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/oauth/login", atprotologin.Redirect)
		route.Get("/oauth/callback", atprotologin.Callback)
	})

	// The web app routes on the client, so every page it can open loads the same shell.
	route.Fallback(func(*web.Request) *web.Response {
		return web.File("public/build/index.html")
	})
}
