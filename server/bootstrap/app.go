package bootstrap

import (
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/middleware"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Configure: configure,
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			// The web app calls /api from its own origin, logged in with its session cookie...
			m.API = slices.Clone(m.Web)

			// Workout notes sync exactly as written, spaces and blank lines included...
			written := []string{"lines.*.text", "routines.*.title", "routines.*.lines.*"}
			m.Replace(middleware.TrimStrings{Except: written})
			m.Replace(middleware.ConvertEmptyStrings{Except: written})
		},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
		Views:    resources.Views,
	}
}

func configure(cfg *config.Config, env *config.Env) {
	// People open Heft from the Home Screen about once a day, so a login lasts as long as an unused OAuth session (see atproto.Prune)...
	cfg.Session.Lifetime = time.Duration(env.Int("SESSION_LIFETIME", 180*24*60)) * time.Minute
}
