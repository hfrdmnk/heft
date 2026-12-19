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
		route.Patch("/log", workoutlog.Update)
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
