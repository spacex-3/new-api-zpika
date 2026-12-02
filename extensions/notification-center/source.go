package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Source exposes SELECT only. It never imports new-api models, runs migrations,
// creates triggers, locks business rows or executes user-supplied SQL.
type Source struct {
	db      *sql.DB
	dialect string
}

type Row map[string]string

func openSource(dialect, dsn string) (*Source, error) {
	var db *sql.DB
	var err error
	switch dialect {
	case "postgres":
		cfg, parseErr := pgx.ParseConfig(dsn)
		if parseErr != nil {
			return nil, errors.New("invalid PostgreSQL source configuration")
		}
		cfg.RuntimeParams["default_transaction_read_only"] = "on"
		cfg.RuntimeParams["statement_timeout"] = "2000"
		cfg.RuntimeParams["lock_timeout"] = "100"
		cfg.ConnectTimeout = 3 * time.Second
		db = stdlib.OpenDB(*cfg)
	case "mysql":
		cfg, parseErr := mysql.ParseDSN(dsn)
		if parseErr != nil {
			return nil, errors.New("invalid MySQL source configuration")
		}
		cfg.MultiStatements = false
		cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 3*time.Second, 3*time.Second, 3*time.Second
		connector, connectorErr := mysql.NewConnector(cfg)
		if connectorErr != nil {
			return nil, errors.New("invalid MySQL source configuration")
		}
		db = sql.OpenDB(connector)
	case "sqlite":
		// Accept a filesystem path, not an arbitrary SQLite URI/pragma string.
		if !filepath.IsAbs(dsn) || strings.ContainsAny(dsn, "?\x00") {
			return nil, errors.New("SQLite source must be an absolute filesystem path")
		}
		u := url.URL{Scheme: "file", Path: dsn}
		q := u.Query()
		q.Set("mode", "ro")
		q.Add("_pragma", "query_only(1)")
		q.Add("_pragma", "busy_timeout(100)")
		u.RawQuery = q.Encode()
		db, err = sql.Open("sqlite", u.String())
	default:
		return nil, errors.New("source dialect must be postgres, mysql or sqlite")
	}
	if err != nil {
		return nil, errors.New("source connection configuration failed")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(5 * time.Minute)
	return &Source{db: db, dialect: dialect}, nil
}

func (s *Source) selectRows(ctx context.Context, query string, args ...any) ([]Row, error) {
	if !strings.HasPrefix(query, "SELECT ") || strings.ContainsAny(query, ";\x00") {
		return nil, errors.New("only fixed SELECT queries are supported")
	}
	if s.dialect == "mysql" {
		query = "SELECT /*+ MAX_EXECUTION_TIME(2000) */ " + strings.TrimPrefix(query, "SELECT ")
	}
	if s.dialect == "postgres" {
		n := 0
		var b strings.Builder
		for _, part := range strings.Split(query, "?") {
			if n > 0 {
				fmt.Fprintf(&b, "$%d", n)
			}
			b.WriteString(part)
			n++
		}
		query = b.String()
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Both remote engines enforce READ ONLY at transaction level. SQLite is
	// additionally opened mode=ro, with query_only enabled for every connection.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, errors.New("source unavailable or read-only transaction unsupported")
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errors.New("source query failed: check read permissions, schema and timeout")
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]Row, 0)
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, errors.New("source row decoding failed")
		}
		row := Row{}
		for i, column := range columns {
			if len(values[i].String) > 262144 {
				return nil, errors.New("source field exceeds read limit")
			}
			row[column] = values[i].String
		}
		result = append(result, row)
		if len(result) > 10001 {
			return nil, errors.New("source row limit exceeded")
		}
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("source read interrupted or timed out")
	}
	return result, nil
}

func integer(v string) int64      { n, _ := strconv.ParseInt(v, 10, 64); return n }
func number(v string) float64     { n, _ := strconv.ParseFloat(v, 64); return n }
func textNumber(n int64) string   { return strconv.FormatInt(n, 10) }
func balance(quota string) string { return strconv.FormatFloat(number(quota)/500000, 'f', 6, 64) }
