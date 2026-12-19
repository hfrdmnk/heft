package clientmetadata

import (
	"net/http"

	"go.laravel.com/web"

	"app/services"
)

func Show(r *web.Request) *web.Response {
	client := services.From(r).ATProto
	if client.Loopback() {
		return web.Abort(http.StatusNotFound)
	}
	if err := client.Ready(); err != nil {
		return web.Fail(err)
	}

	return web.JSON(client.ClientMetadata())
}
