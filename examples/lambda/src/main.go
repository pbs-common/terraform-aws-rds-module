// Command bootstrap is a Lambda handler that verifies connectivity to the
// example Aurora PostgreSQL cluster by writing through the primary endpoint
// and reading the row back through the read-only endpoint.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strconv"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/jackc/pgx/v5"
)

// Aurora PostgreSQL clusters always have this database; the module doesn't create another.
const database = "postgres"

func connect(ctx context.Context, hostVar string) (*pgx.Conn, error) {
	host := os.Getenv(hostVar)
	if host == "" {
		return nil, fmt.Errorf("%s is not set", hostVar)
	}

	port := os.Getenv("DB_PORT")
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return nil, fmt.Errorf("DB_PORT is not a valid port: %w", err)
	}

	// Build the connection string as a URL so url.UserPassword escapes the credentials.
	// The host must be in the string: pgx decides TLS at parse time, and if no host is
	// given it defaults to a Unix socket in /tmp and turns TLS off, which setting cfg.Host
	// afterwards doesn't undo. Aurora PostgreSQL 15+ enforces SSL (rds.force_ssl), so use
	// "require" rather than pgx's default "prefer", which can fall back to plaintext.
	connURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + database,
		RawQuery: "sslmode=require&connect_timeout=5",
	}

	conn, err := pgx.Connect(ctx, connURL.String())
	if err != nil {
		return nil, fmt.Errorf("connecting to %s (%s:%s): %w", hostVar, host, port, err)
	}

	return conn, nil
}

func handler(ctx context.Context) error {
	log.Print("Testing DB")

	log.Print("Connecting to Primary")
	db, err := connect(ctx, "DB_HOST")
	if err != nil {
		return err
	}
	defer db.Close(ctx)

	log.Print("Connecting to Read Only Endpoint")
	dbRO, err := connect(ctx, "DB_READONLY_HOST")
	if err != nil {
		return err
	}
	defer dbRO.Close(ctx)

	statements := []struct{ desc, sql string }{
		{"Create table", "CREATE TABLE IF NOT EXISTS connectivity_test (id SERIAL PRIMARY KEY, name VARCHAR(255))"},
		{"Insert data into table", "INSERT INTO connectivity_test (name) VALUES ('test')"},
	}
	for _, s := range statements {
		log.Print(s.desc)
		if _, err := db.Exec(ctx, s.sql); err != nil {
			return fmt.Errorf("%s: %w", s.desc, err)
		}
	}

	log.Print("Select data from table")
	var name string
	if err := dbRO.QueryRow(ctx, "SELECT name FROM connectivity_test ORDER BY id LIMIT 1").Scan(&name); err != nil {
		return fmt.Errorf("reading from read-only endpoint: %w", err)
	}

	log.Print("Verify results")
	if name != "test" {
		return fmt.Errorf("unexpected value from read-only endpoint: got %q, want %q", name, "test")
	}

	log.Print("DB connectivity verified")
	return nil
}

func main() {
	lambda.Start(handler)
}
