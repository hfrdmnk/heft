package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

// Views holds resources/views rooted at that directory, as Laravel reads it
// from disk in debug mode.
var Views, _ = fs.Sub(files, "views")
