// Command bootstrap is a Lambda handler that verifies connectivity to the
// example RDS cluster by writing through the primary endpoint and reading the
// row back through the read-only endpoint.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/go-sql-driver/mysql"
)

func dsn(host string) string {
	cfg := mysql.NewConfig()
	cfg.User = os.Getenv("MYSQL_USER")
	cfg.Passwd = os.Getenv("MYSQL_PASSWORD")
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(host, "3306")
	cfg.Timeout = 5 * time.Second
	return cfg.FormatDSN()
}

func connect(ctx context.Context, envVar string) (*sql.DB, error) {
	host := os.Getenv(envVar)
	if host == "" {
		return nil, fmt.Errorf("%s is not set", envVar)
	}

	db, err := sql.Open("mysql", dsn(host))
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", envVar, err)
	}

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connecting to %s (%s): %w", envVar, host, err)
	}

	return db, nil
}

func handler(ctx context.Context) error {
	log.Print("Testing DB")

	log.Print("Connecting to Primary")
	db, err := connect(ctx, "MYSQL_HOST")
	if err != nil {
		return err
	}
	defer db.Close()

	log.Print("Connecting to Read Only Endpoint")
	dbRO, err := connect(ctx, "MYSQL_READONLY_HOST")
	if err != nil {
		return err
	}
	defer dbRO.Close()

	statements := []struct{ desc, sql string }{
		{"Create DB if not exists", "CREATE DATABASE IF NOT EXISTS test"},
		{"Create table", "CREATE TABLE IF NOT EXISTS test.test (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(255))"},
		{"Insert data into table", "INSERT INTO test.test (name) VALUES ('test')"},
	}
	for _, s := range statements {
		log.Print(s.desc)
		if _, err := db.ExecContext(ctx, s.sql); err != nil {
			return fmt.Errorf("%s: %w", s.desc, err)
		}
	}

	log.Print("Select data from table")
	var name string
	if err := dbRO.QueryRowContext(ctx, "SELECT name FROM test.test ORDER BY id LIMIT 1").Scan(&name); err != nil {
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
