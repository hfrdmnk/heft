package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/currentuser"
	"app/handlers/sessions"
	"app/handlers/workoutlog"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/user", currentuser.Show)
		route.Delete("/session", sessions.Destroy)
		route.Get("/log", workoutlog.Show)
		// The most a valid push holds: 200 lines of 6 fields, 50 routines of up to 204, and 250 deletions...
		route.Patch("/log", workoutlog.Update).Limits(web.Limits{Fields: 12_000})
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
