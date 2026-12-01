package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"finallyshell/internal/ai"
	"finallyshell/locales"
)

// aiDatabaseTools are the assistant's tools on a database tab: reading the
// schema, and running read-only SQL. Writes stay the user's.
func (a *App) aiDatabaseTools() []ai.Tool {
	return []ai.Tool{
		{Type: "function", Function: ai.ToolFunc{
			Name:        "list_database_tables",
			Description: "列出当前数据库里的表和视图。回答表结构、字段、关系之前先调用它。",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}, "required": []string{}},
		}},
		{Type: "function", Function: ai.ToolFunc{
			Name: "run_read_query",
			Description: "在当前 MySQL/PostgreSQL 数据库执行一条只读 SQL（SELECT、SHOW、EXPLAIN、DESCRIBE、WITH），返回列和行。" +
				"不能执行 INSERT、UPDATE、DELETE、DDL 等写操作；这些由用户在编辑器里自己运行。",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"sql": map[string]any{"type": "string", "description": "一条只读 SQL。"},
				},
				"required": []string{"sql"},
			},
		}},
	}
}

// aiDatabaseSystem tells the model what database it is looking at.
func (a *App) aiDatabaseSystem(s *Session) string {
	if s == nil || !s.isDatabase() {
		return ""
	}
	h := s.Host
	kind := "MySQL"
	if h.IsPostgres() {
		kind = "PostgreSQL"
	}
	msg := fmt.Sprintf("\n\n[当前环境] 用户打开的是 %s 数据库 %s，主机 %s。", kind, h.DatabaseName(), h.AddrPort(h.DatabasePort()))
	msg += "你可以调用 list_database_tables 查看表，调用 run_read_query 执行只读 SQL。"
	msg += "不要生成或执行写操作；需要写操作时给出 SQL，让用户自己运行。"
	return msg
}

// aiDatabaseTables is the tool's answer: the tables the schema browser has.
func (a *App) aiDatabaseTables(s *Session) string {
	if s == nil || s.db == nil {
		return locales.AiNoSession()
	}
	if !s.dbState.loaded {
		a.dbLoadTables(s)
	}
	names := append(append([]string{}, s.dbState.tables...), s.dbState.views...)
	if len(names) == 0 {
		return "(no tables)"
	}
	return strings.Join(names, "\n")
}

// aiDatabaseQuery runs sql if it is read-only, on a goroutine of its own,
// and puts the result in the conversation.
func (a *App) aiDatabaseQuery(s *Session, call ai.ToolCall, sqlText string) {
	if s == nil || s.db == nil {
		a.aiToolResult(s, call, locales.AiNoSession())
		a.aiNextCall(s)
		return
	}
	if !dbReadOnly(sqlText) {
		a.aiToolResult(s, call, "只允许只读 SQL：SELECT、SHOW、EXPLAIN、DESCRIBE、WITH。")
		a.aiNextCall(s)
		return
	}
	seq := s.ai.seq
	go func() {
		cols, rows, msg, err := dbExecute(context.Background(), s.db, sqlText)
		var text string
		if err != nil {
			text = err.Error()
		} else {
			var b strings.Builder
			b.WriteString(strings.Join(cols, " | "))
			b.WriteByte('\n')
			for _, row := range rows {
				b.WriteString(strings.Join(row, " | "))
				b.WriteByte('\n')
			}
			if msg != "" {
				b.WriteString(msg)
			}
			text = b.String()
		}
		a.post(func() {
			if seq != s.ai.seq {
				return
			}
			a.aiToolResult(s, call, text)
			a.aiNextCall(s)
		})
	}()
}

var dbWriteWord = regexp.MustCompile(`(?i)\b(insert|update|delete|merge|create|alter|drop|truncate|grant|revoke|call|do|copy|vacuum)\b`)

func dbReadOnly(q string) bool {
	for _, stmt := range splitSQL(q) {
		fields := strings.Fields(strings.ToLower(strings.TrimSpace(stmt)))
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "select", "show", "explain", "describe", "desc", "values", "table":
			continue
		case "with":
			// WITH may wrap a write; only a query body is safe.
			if dbWriteWord.MatchString(stmt) {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func (a *App) aiDatabaseTablesResult(s *Session, call ai.ToolCall) {
	text := a.aiDatabaseTables(s)
	a.aiToolResult(s, call, text)
	a.aiNextCall(s)
}
