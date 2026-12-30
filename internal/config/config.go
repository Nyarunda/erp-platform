// Package config reads the program's settings from environment variables.
package config

import (
	"fmt"
	"os"
)

const (
	appDatabase   = "ERP_DATABASE_URL"
	ownerDatabase = "ERP_OWNER_DATABASE_URL"
	address       = "ERP_ADDRESS"
)

// AppDatabaseURL is the connection for serving requests. Its role cannot bypass row security.
func AppDatabaseURL() (string, error) { return required(appDatabase) }

// OwnerDatabaseURL is the connection for migrations. The server never uses it.
func OwnerDatabaseURL() (string, error) { return required(ownerDatabase) }

// Address is where the server listens. By default only this computer can reach it.
func Address() string {
	if v := os.Getenv(address); v != "" {
		return v
	}
	return "127.0.0.1:8080"
}

func required(name string) (string, error) {
	if v := os.Getenv(name); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("set %s; see docs/running.md", name)
}
