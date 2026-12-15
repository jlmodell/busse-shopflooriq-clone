// Package deps keeps Fiber v3 and the MongoDB Go driver v2 required in go.mod
// before any handler imports them. go mod tidy removes modules that no package
// imports, and those two are not referenced by domain code yet. Delete this
// file once cmd/sfiq or another package imports them directly.
package deps

import (
	_ "github.com/gofiber/fiber/v3"
	_ "go.mongodb.org/mongo-driver/v2/mongo"
)
