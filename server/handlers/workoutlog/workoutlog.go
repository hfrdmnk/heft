package workoutlog

import (
	"go.laravel.com/web"

	"app/atproto"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	pds, err := services.From(r).ATProto.PDS(r)
	if err != nil {
		return web.Fail(err)
	}

	log, err := atproto.PullLog(r, pds)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(log)
}

func Update(r *web.Request) *web.Response {
	changes, err := r.Validate[atproto.Changes]()
	if err != nil {
		return web.Fail(err)
	}

	pds, err := services.From(r).ATProto.PDS(r)
	if err != nil {
		return web.Fail(err)
	}

	newer, err := atproto.PushLog(r, pds, changes)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(newer)
}
