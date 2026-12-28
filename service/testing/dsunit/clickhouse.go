package dsunit

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/viant/dsc"
)

const clickHouseDriver = "clickhouse"

type clickHouseFactory struct {
	base dsc.ManagerFactory
}

func (f clickHouseFactory) Create(config *dsc.Config) (dsc.Manager, error) {
	base, err := f.base.Create(config)
	if err != nil {
		return nil, err
	}
	manager := &clickHouseManager{}
	manager.AbstractManager = dsc.NewAbstractManager(config, base.ConnectionProvider(), manager)
	return manager, nil
}

func (f clickHouseFactory) CreateFromURL(location string) (dsc.Manager, error) {
	config, err := dsc.NewConfigFromURL(location)
	if err != nil {
		return nil, err
	}
	return f.Create(config)
}

type clickHouseManager struct {
	*dsc.AbstractManager
}

func (m *clickHouseManager) ReadAllOnWithHandlerOnConnection(connection dsc.Connection, query string, args []interface{}, handler func(dsc.Scanner) (bool, error)) error {
	m.Acquire()
	// The ClickHouse driver's Prepare method is for insert batches. Reads use Query directly.
	db := connection.Unwrap((*sql.DB)(nil)).(*sql.DB)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	scanner := dsc.NewScanner(clickHouseRows{rows})
	for rows.Next() {
		next, err := handler(scanner)
		if err != nil {
			return err
		}
		if !next {
			break
		}
	}
	return rows.Err()
}

type clickHouseRows struct {
	*sql.Rows
}

func (s clickHouseRows) ColumnTypes() ([]dsc.ColumnType, error) {
	types, err := s.Rows.ColumnTypes()
	columns := make([]dsc.ColumnType, len(types))
	for i, column := range types {
		columns[i] = column
	}
	return columns, err
}

func (m *clickHouseManager) ExecuteOnConnection(connection dsc.Connection, query string, args []interface{}) (sql.Result, error) {
	m.Acquire()
	db := connection.Unwrap((*sql.DB)(nil)).(*sql.DB)
	// DSUnit uses an unconditional DELETE for empty datasets and clear markers.
	words := strings.Fields(query)
	if len(args) == 0 && len(words) == 3 && strings.EqualFold(words[0], "delete") && strings.EqualFold(words[1], "from") {
		query = "TRUNCATE TABLE " + strings.TrimSuffix(words[2], ";") + " SYNC"
	}
	if _, err := db.Exec(query, args...); err != nil {
		return nil, err
	}
	return dsc.NewSQLResult(0, 0), nil
}

func (m *clickHouseManager) PersistData(connection dsc.Connection, data interface{}, table string, keySetter dsc.KeySetter, sqlProvider func(interface{}) *dsc.ParametrizedSQL) (int, error) {
	rows, ok := data.([]interface{})
	if !ok || keySetter != nil {
		return m.AbstractManager.PersistData(connection, data, table, keySetter, sqlProvider)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if _, ok := rows[0].(map[string]interface{}); !ok || sqlProvider(rows[0]).Type != dsc.SQLTypeInsert {
		return m.AbstractManager.PersistData(connection, data, table, keySetter, sqlProvider)
	}

	// JSONEachRow preserves sparse records, arrays and exact integers. Bound the insert
	// blocks so wide fixture tables can load on a small test server.
	const batchSize = 1024
	db := connection.Unwrap((*sql.DB)(nil)).(*sql.DB)
	ctx := clickhouse.Context(context.Background(), clickhouse.WithSettings(clickhouse.Settings{
		"date_time_input_format":                   "best_effort",
		"input_format_defaults_for_omitted_fields": 1,
		"input_format_parallel_parsing":            0,
	}))
	prefix := "INSERT INTO " + clickHouseTable(table) + " FORMAT JSONEachRow\n"
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	for start := 0; start < len(rows); start += batchSize {
		end := min(start+batchSize, len(rows))
		body.Reset()
		body.WriteString(prefix)
		for i, row := range rows[start:end] {
			if err := encoder.Encode(row); err != nil {
				return start, fmt.Errorf("encode %s fixture row %d: %w", table, start+i+1, err)
			}
		}
		m.Acquire()
		if _, err := db.ExecContext(ctx, body.String()); err != nil {
			return start, fmt.Errorf("insert %s fixture rows %d–%d: %w", table, start+1, end, err)
		}
	}
	return len(rows), nil
}

type clickHouseDialect struct {
	dsc.DefaultDialect
}

func (d clickHouseDialect) GetDatastores(manager dsc.Manager) ([]string, error) {
	return readClickHouseNames(manager, "SELECT name FROM system.databases")
}

func (d clickHouseDialect) GetTables(manager dsc.Manager, database string) ([]string, error) {
	return readClickHouseNames(manager, "SELECT name FROM system.tables WHERE database = ?", database)
}

func (d clickHouseDialect) GetCurrentDatastore(manager dsc.Manager) (string, error) {
	names, err := readClickHouseNames(manager, "SELECT currentDatabase()")
	if err != nil || len(names) == 0 {
		return "", err
	}
	return names[0], nil
}

func readClickHouseNames(manager dsc.Manager, query string, args ...interface{}) ([]string, error) {
	var names []string
	err := manager.ReadAllWithHandler(query, args, func(scanner dsc.Scanner) (bool, error) {
		var name string
		if err := scanner.Scan(&name); err != nil {
			return false, err
		}
		names = append(names, name)
		return true, nil
	})
	return names, err
}

func (d clickHouseDialect) CanCreateDatastore(dsc.Manager) bool { return true }
func (d clickHouseDialect) CanDropDatastore(dsc.Manager) bool   { return true }

func (d clickHouseDialect) CreateDatastore(manager dsc.Manager, database string) error {
	_, err := manager.Execute("CREATE DATABASE " + clickHouseIdentifier(database))
	return err
}

func (d clickHouseDialect) DropDatastore(manager dsc.Manager, database string) error {
	_, err := manager.Execute("DROP DATABASE " + clickHouseIdentifier(database) + " SYNC")
	return err
}

func (d clickHouseDialect) DropTable(manager dsc.Manager, database, table string) error {
	_, err := manager.Execute("DROP TABLE " + clickHouseIdentifier(database) + "." + clickHouseIdentifier(table) + " SYNC")
	return err
}

func (d clickHouseDialect) GetColumns(manager dsc.Manager, database, table string) ([]dsc.Column, error) {
	connection, err := manager.ConnectionProvider().Get()
	if err != nil {
		return nil, err
	}
	defer connection.Close()
	db := connection.Unwrap((*sql.DB)(nil)).(*sql.DB)
	rows, err := db.Query("SELECT * FROM " + clickHouseIdentifier(database) + "." + clickHouseIdentifier(table) + " LIMIT 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	columns := make([]dsc.Column, len(types))
	for i, column := range types {
		columns[i] = column
	}
	return columns, err
}

func (d clickHouseDialect) ShowCreateTable(manager dsc.Manager, table string) (string, error) {
	ddl, err := readClickHouseNames(manager, "SHOW CREATE TABLE "+clickHouseTable(table))
	if err != nil || len(ddl) == 0 {
		return "", err
	}
	return ddl[0], nil
}

func (d clickHouseDialect) EachTable(manager dsc.Manager, handler func(string) error) error {
	database, err := d.GetCurrentDatastore(manager)
	if err != nil {
		return err
	}
	tables, err := d.GetTables(manager, database)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if err := handler(table); err != nil {
			return err
		}
	}
	return nil
}

func (d clickHouseDialect) Ping(manager dsc.Manager) error {
	connection, err := manager.ConnectionProvider().Get()
	if err != nil {
		return err
	}
	defer connection.Close()
	return connection.Unwrap((*sql.DB)(nil)).(*sql.DB).Ping()
}

var clickHouseIdentifierEscapes = strings.NewReplacer("\\", "\\\\", "`", "\\`")

func clickHouseIdentifier(name string) string {
	return "`" + clickHouseIdentifierEscapes.Replace(name) + "`"
}

func clickHouseTable(name string) string {
	if database, table, qualified := strings.Cut(name, "."); qualified {
		return clickHouseIdentifier(database) + "." + clickHouseIdentifier(table)
	}
	return clickHouseIdentifier(name)
}
