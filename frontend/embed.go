package frontend

import "embed"

// DistFS embeds the built Vite frontend assets from dist/ so cmd/todo-desktop
// can serve them cleanly without parent-directory embed paths.
//
//go:embed all:dist
var DistFS embed.FS
