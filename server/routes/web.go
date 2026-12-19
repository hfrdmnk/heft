package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Web(route *routing.Router, cfg *config.Config) {
	// The web app routes on the client, so every page it can open loads the same shell.
	route.Fallback(func(*web.Request) *web.Response {
		return web.File("public/build/index.html")
	})
}
