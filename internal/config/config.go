// Package config reads the program's settings from environment variables.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

const (
	appDatabase   = "ERP_DATABASE_URL"
	ownerDatabase = "ERP_OWNER_DATABASE_URL"
	address       = "ERP_ADDRESS"
	publicAddress = "ERP_PUBLIC_ADDRESS"
	secretKey     = "ERP_SECRET_KEY"
)

// AppDatabaseURL is the directory, for serving requests. Clients' databases are on the same
// server and use the same role, which cannot bypass row security.
func AppDatabaseURL() (string, error) { return required(appDatabase) }

// OwnerDatabaseURL is the directory, for commands that create and update databases. The server
// never uses it.
func OwnerDatabaseURL() (string, error) { return required(ownerDatabase) }

// Address is where the server listens. By default only this computer can reach it.
func Address() string {
	if v := os.Getenv(address); v != "" {
		return v
	}
	return "127.0.0.1:8080"
}

// PublicAddress is where users open the pages. Commands use it to print links.
func PublicAddress() string {
	if v := os.Getenv(publicAddress); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://localhost:8080"
}

// SecretKey encrypts the authenticator secrets in the database.
func SecretKey() ([]byte, error) {
	text, err := required(secretKey)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("%s is not a key; make one with \"erp new-key\"", secretKey)
	}
	return key, nil
}

func required(name string) (string, error) {
	if v := os.Getenv(name); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("set %s; see docs/running.md", name)
}
