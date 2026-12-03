package core

// Version is the canonical Agent Todo release version shared across
// todo-cli, todo-mcp, and todo-desktop. Build scripts and GitHub Releases
// override this via:
//
//	-ldflags "-X github.com/kedaya/todo/internal/core.Version=X.Y.Z"
var Version = "0.1.7"
