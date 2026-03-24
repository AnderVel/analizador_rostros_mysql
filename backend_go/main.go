package main

import (
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

type Face struct {
	ID       int
	FileName string
	FilePath string
	Age      int
	Gender   string
	Emotion  string
	Created  string
}

type PageData struct {
	Message string
	Error   string
	Query   string
	Results []Face
}

var tpl *template.Template
var db *sql.DB

var allowedFields = map[string]string{
	"age":     "number",
	"gender":  "text",
	"emotion": "text",
}

var allowedTextValues = map[string][]string{
	"gender":  {"man", "woman"},
	"emotion": {"happy", "sad", "angry", "neutral", "fear", "surprise", "disgust"},
}

func main() {
	var err error

	dsn := "root:123456@tcp(127.0.0.1:3306)/rostrosdb?parseTime=true"
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}

	tpl = template.Must(template.ParseFiles("templates/index.html"))

	http.HandleFunc("/", homeHandler)
	http.HandleFunc("/query", queryHandler)

	fmt.Println("Servidor Go corriendo en http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	tpl.Execute(w, PageData{})
}

func queryHandler(w http.ResponseWriter, r *http.Request) {
	data := PageData{}
	query := strings.TrimSpace(r.FormValue("query"))
	data.Query = query

	if query == "" {
		data.Error = "La consulta está vacía"
		tpl.Execute(w, data)
		return
	}

	whereSQL, args, err := validateQuery(query)
	if err != nil {
		saveHistory(query, "ERROR", err.Error())
		data.Error = err.Error()
		tpl.Execute(w, data)
		return
	}

	sqlQuery := "SELECT id, file_name, file_path, age, gender, emotion, created_at FROM faces " + whereSQL + " ORDER BY id DESC"

	rows, err := db.Query(sqlQuery, args...)
	if err != nil {
		saveHistory(query, "ERROR", err.Error())
		data.Error = err.Error()
		tpl.Execute(w, data)
		return
	}
	defer rows.Close()

	var results []Face
	for rows.Next() {
		var f Face
		err := rows.Scan(&f.ID, &f.FileName, &f.FilePath, &f.Age, &f.Gender, &f.Emotion, &f.Created)
		if err != nil {
			saveHistory(query, "ERROR", err.Error())
			data.Error = err.Error()
			tpl.Execute(w, data)
			return
		}
		results = append(results, f)
	}

	saveHistory(query, "EXITOSA", "")
	data.Results = results
	data.Message = fmt.Sprintf("Consulta válida. Resultados encontrados: %d", len(results))
	tpl.Execute(w, data)
}

func saveHistory(queryText, status, errMsg string) {
	_, _ = db.Exec(
		"INSERT INTO query_history (query_text, result_status, error_message) VALUES (?, ?, ?)",
		queryText, status, errMsg,
	)
}

func validateQuery(query string) (string, []interface{}, error) {
	query = strings.TrimSpace(query)

	syntaxRegex := regexp.MustCompile(`(?i)^FIND\s+faces\s+WHERE\s+.+$`)
	if !syntaxRegex.MatchString(query) {
		return "", nil, fmt.Errorf("Error sintáctico: la consulta debe iniciar con FIND faces WHERE")
	}

	rest := regexp.MustCompile(`(?i)^FIND\s+faces\s+WHERE\s+`).ReplaceAllString(query, "")
	tokens := splitConditions(rest)
	if len(tokens) == 0 {
		return "", nil, fmt.Errorf("Error sintáctico: no hay condiciones")
	}

	var sqlParts []string
	var args []interface{}

	for i := 0; i < len(tokens); i++ {
		part := strings.TrimSpace(tokens[i])

		if strings.EqualFold(part, "AND") || strings.EqualFold(part, "OR") {
			sqlParts = append(sqlParts, strings.ToUpper(part))
			continue
		}

		field, operator, value, err := parseCondition(part)
		if err != nil {
			return "", nil, err
		}

		fieldType, ok := allowedFields[field]
		if !ok {
			return "", nil, fmt.Errorf("Error semántico: campo '%s' no permitido", field)
		}

		if fieldType == "number" {
			n, err := strconv.Atoi(value)
			if err != nil {
				return "", nil, fmt.Errorf("Error semántico: el campo '%s' requiere un número", field)
			}
			sqlParts = append(sqlParts, fmt.Sprintf("%s %s ?", field, operator))
			args = append(args, n)
		} else {
			cleanValue := strings.Trim(value, `"`)
			valid := false
			for _, allowed := range allowedTextValues[field] {
				if strings.EqualFold(cleanValue, allowed) {
					valid = true
					break
				}
			}
			if !valid {
				return "", nil, fmt.Errorf("Error semántico: valor '%s' no permitido para '%s'", cleanValue, field)
			}
			if operator != "=" && operator != "!=" {
				return "", nil, fmt.Errorf("Error semántico: operador '%s' no válido para '%s'", operator, field)
			}
			sqlParts = append(sqlParts, fmt.Sprintf("%s %s ?", field, operator))
			args = append(args, strings.ToLower(cleanValue))
		}
	}

	return "WHERE " + strings.Join(sqlParts, " "), args, nil
}

func splitConditions(s string) []string {
	re := regexp.MustCompile(`(?i)\s+(AND|OR)\s+`)
	matches := re.FindAllStringIndex(s, -1)

	if len(matches) == 0 {
		return []string{s}
	}

	var parts []string
	last := 0
	for _, m := range matches {
		parts = append(parts, strings.TrimSpace(s[last:m[0]]))
		parts = append(parts, strings.TrimSpace(s[m[0]:m[1]]))
		last = m[1]
	}
	parts = append(parts, strings.TrimSpace(s[last:]))
	return parts
}

func parseCondition(part string) (string, string, string, error) {
	re := regexp.MustCompile(`(?i)^([a-z_]+)\s*(=|!=|>=|<=|>|<)\s*("?[^"]+"?|\d+)$`)
	m := re.FindStringSubmatch(part)

	if len(m) != 4 {
		return "", "", "", fmt.Errorf("Error sintáctico: condición inválida '%s'", part)
	}

	field := strings.ToLower(m[1])
	operator := m[2]
	value := m[3]
	return field, operator, value, nil
}