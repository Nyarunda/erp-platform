// Package dev holds the database setup for development and tests. The program itself must not use it.
package dev

import _ "embed"

// Roles creates the two database roles if they are missing.
//
//go:embed roles.sql
var Roles string

// Password is the public password of both development roles.
const Password = "local-only"
