package acceptance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"time"

	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v4"
)

// PGStore 是真实 PostgreSQL 的种子/快照适配器。
// 只应由 CLI 在一次性验收库上使用；Reset 会 DROP SCHEMA public。
// pgx.Conn 不是并发安全的，Runner 必须串行调用。
type PGStore struct {
	conn        *pgx.Conn
	tableName   map[string]string
	schemaSQL   string
	columnTypes map[string]string
}

func NewPGStore(ctx context.Context, databaseURL string, tableName map[string]string, schemaSQL string) (*PGStore, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, "SET statement_timeout = '60s'"); err != nil {
		conn.Close(ctx)
		return nil, fmt.Errorf("set statement_timeout: %w", err)
	}
	return &PGStore{conn: conn, tableName: tableName, schemaSQL: schemaSQL}, nil
}

func (s *PGStore) Close(ctx context.Context) error {
	return s.conn.Close(ctx)
}

// AllTables 返回全部物理表 ID，用于整库 diff。
func (s *PGStore) AllTables() []string {
	out := make([]string, 0, len(s.tableName))
	for table := range s.tableName {
		out = append(out, table)
	}
	sort.Strings(out)
	return out
}

func (s *PGStore) Reset(ctx context.Context, clock string) error {
	if _, err := s.conn.Exec(ctx, "DROP SCHEMA IF EXISTS public CASCADE"); err != nil {
		return err
	}
	if _, err := s.conn.Exec(ctx, "CREATE SCHEMA public"); err != nil {
		return err
	}
	schema := s.schemaSQL
	if clock != "" {
		if _, err := time.Parse(time.RFC3339, clock); err != nil {
			return fmt.Errorf("invalid clock %q: %w", clock, err)
		}
		schema = strings.ReplaceAll(schema, "DEFAULT (now())", fmt.Sprintf("DEFAULT ('%s'::timestamp)", clock))
	}
	for i, stmt := range splitStatements(schema) {
		if _, err := s.conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("apply schema statement %d (%.120s): %w", i, stmt, err)
		}
	}
	return nil
}

func (s *PGStore) Seed(ctx context.Context, rows map[string][]map[string]any) error {
	if err := s.loadColumnTypes(ctx); err != nil {
		return err
	}
	tables := make([]string, 0, len(rows))
	for table := range rows {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, tableID := range tables {
		items := rows[tableID]
		if len(items) == 0 {
			continue
		}
		table, ok := s.tableName[tableID]
		if !ok {
			return fmt.Errorf("unknown table %s", tableID)
		}
		for _, row := range items {
			columns := make([]string, 0, len(row))
			for column := range row {
				columns = append(columns, column)
			}
			sort.Strings(columns)
			placeholders := make([]string, len(columns))
			values := make([]any, len(columns))
			for i, column := range columns {
				placeholders[i] = fmt.Sprintf("$%d", i+1)
				values[i] = encodeDBValue(s.seedValue(table, column, row[column]))
			}
			quoted := make([]string, len(columns))
			for i, column := range columns {
				quoted[i] = pgx.Identifier{column}.Sanitize()
			}
			sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
				pgx.Identifier{table}.Sanitize(),
				strings.Join(quoted, ", "),
				strings.Join(placeholders, ", "),
			)
			if _, err := s.conn.Exec(ctx, sql, values...); err != nil {
				return fmt.Errorf("seed %s: %w", tableID, err)
			}
		}
	}
	return nil
}

func (s *PGStore) loadColumnTypes(ctx context.Context) error {
	if s.columnTypes != nil {
		return nil
	}
	rows, err := s.conn.Query(ctx, `SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema = 'public'`)
	if err != nil {
		return fmt.Errorf("load column types: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var table, column, dataType string
		if err := rows.Scan(&table, &column, &dataType); err != nil {
			return err
		}
		out[table+"."+column] = dataType
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.columnTypes = out
	return nil
}

func (s *PGStore) seedValue(table, column string, value any) any {
	if !strings.Contains(s.columnTypes[table+"."+column], "timestamp") {
		return value
	}
	switch n := value.(type) {
	case int:
		return time.Unix(int64(n), 0).UTC()
	case int64:
		return time.Unix(n, 0).UTC()
	case float64:
		return time.Unix(int64(n), 0).UTC()
	}
	return value
}

func (s *PGStore) Snapshot(ctx context.Context, tables []string) (map[string][]map[string]any, error) {
	out := map[string][]map[string]any{}
	for _, tableID := range tables {
		table, ok := s.tableName[tableID]
		if !ok {
			return nil, fmt.Errorf("unknown table %s", tableID)
		}
		rows, err := s.conn.Query(ctx, fmt.Sprintf("SELECT * FROM %s ORDER BY \"id\"", pgx.Identifier{table}.Sanitize()))
		if err != nil {
			return nil, fmt.Errorf("snapshot %s: %w", tableID, err)
		}
		fields := rows.FieldDescriptions()
		items := []map[string]any{}
		for rows.Next() {
			values, err := rows.Values()
			if err != nil {
				rows.Close()
				return nil, err
			}
			row := map[string]any{}
			for i, field := range fields {
				row[string(field.Name)] = values[i]
			}
			items = append(items, row)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out[tableID] = items
	}
	return out, nil
}

// splitStatements 去掉整行 SQL 注释后按分号切分。
// 只用于 gen-db 生成的简单 DDL，不支持字符串内分号。
func splitStatements(sql string) []string {
	var b strings.Builder
	for _, line := range strings.Split(sql, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	out := []string{}
	for _, stmt := range strings.Split(b.String(), ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt != "" {
			out = append(out, stmt)
		}
	}
	return out
}

func encodeDBValue(v any) any {
	switch value := v.(type) {
	case map[string]any, []any:
		b, err := json.Marshal(value)
		if err != nil {
			return fmt.Sprint(value)
		}
		return string(b)
	}
	return v
}

// LoadTableNames 读取 contracts/data/tables/*.yaml 的契约 ID → 物理表名。
func LoadTableNames(root string) (map[string]string, error) {
	out := map[string]string{}
	files, err := filepath.Glob(filepath.Join(root, "contracts/data/tables/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc struct {
			ID    string `yaml:"id"`
			Table struct {
				Name string `yaml:"name"`
			} `yaml:"table"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
		if doc.ID != "" && doc.Table.Name != "" {
			out[doc.ID] = doc.Table.Name
		}
	}
	storagePath := filepath.Join(root, "contracts/data/storage.yaml")
	if b, err := os.ReadFile(storagePath); err == nil {
		var doc struct {
			Tables map[string]map[string]map[string]struct {
				Table     string `yaml:"table"`
				ArchiveOf string `yaml:"archive_of"`
			} `yaml:"tables"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
		for engine, databases := range doc.Tables {
			for database, entries := range databases {
				for key, entry := range entries {
					if entry.ArchiveOf != "" {
						continue
					}
					if name := out[entry.Table]; name != "" {
						out[contractid.StorageTableID(engine, database, key)] = name
					}
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return out, nil
}
