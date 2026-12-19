package currentuser

import (
	"go.laravel.com/web"

	"app/models"
)

func Show(r *web.Request) *web.Response {
	return web.JSON(models.CurrentUser(r))
}
