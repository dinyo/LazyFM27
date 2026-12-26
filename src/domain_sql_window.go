package main

import (
	"database/sql"
	"fmt"
	"strings"
)

type sqlRowWindow struct {
	columns []sqlColumn
	byPath  map[string]sqlColumn
}

func loadSQLRowWindow(db *sql.DB, table string) (*sqlRowWindow, error) {
	rows, err := db.Query(`SELECT ord, col_name, path, kind FROM record_columns WHERE table_name=? ORDER BY ord`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &sqlRowWindow{byPath: map[string]sqlColumn{}}
	for rows.Next() {
		var col sqlColumn
		if err := rows.Scan(&col.ord, &col.name, &col.path, &col.kind); err != nil {
			return nil, err
		}
		out.columns = append(out.columns, col)
		out.byPath[col.path] = col
	}
	return out, rows.Err()
}

func (w *sqlRowWindow) col(path string) (string, bool) {
	col, ok := w.byPath[path]
	if !ok {
		return "", false
	}
	return quoted(col.name), true
}

func readSQLWindowRows(db *sql.DB, table string, w *sqlRowWindow, where string, args []any, order string, limit, offset int) ([]object, error) {
	selectCols := []string{"rid"}
	for _, col := range w.columns {
		selectCols = append(selectCols, quoted(col.name))
	}
	query := `SELECT ` + strings.Join(selectCols, ",") + ` FROM ` + quoted(table) + ` WHERE ` + where + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := db.Query(query, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []object{}
	raw := make([]any, len(selectCols))
	ptrs := make([]any, len(selectCols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	for rows.Next() {
		for i := range raw {
			raw[i] = nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		record := object{}
		for i, col := range w.columns {
			unflattenSet(record, col.path, decodeCell(col.kind, raw[i+1]))
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

func filterString(f object, key, fallback string) string {
	value := stringValue(f[key])
	if value == "" {
		return fallback
	}
	return value
}

func filterNumber(f object, key string, fallback float64) float64 {
	if value, ok := domainNumber(f[key]); ok {
		return value
	}
	return fallback
}

func fastWindowEligible(request object) bool {
	mode := stringValue(request["mode"])
	if mode != "players" && mode != "staff" {
		return false
	}
	filters := asObject(request["filters"])
	if filters == nil {
		filters = object{}
	}
	if stringValue(filters["search"]) != "" || stringValue(filters["nat"]) != "" || stringValue(filters["div"]) != "" {
		return false
	}
	if len(asSlice(filters["pos"])) != 0 || len(asSlice(filters["advF"])) != 0 {
		return false
	}
	if filterNumber(filters, "ageMin", 0) != 0 || filterNumber(filters, "ageMax", 99) != 99 ||
		filterNumber(filters, "caMin", 0) != 0 || filterNumber(filters, "caMax", 999) != 999 ||
		filterNumber(filters, "paMin", 0) != 0 || filterNumber(filters, "paMax", 999) != 999 ||
		filterNumber(filters, "heightMin", 0) != 0 || filterNumber(filters, "heightMax", 999) != 999 {
		return false
	}
	if stringValue(filters["foot"]) != "" || stringValue(filters["loanStatus"]) != "" ||
		stringValue(filters["transferStatus"]) != "" || stringValue(filters["contract"]) != "" ||
		stringValue(filters["contractExpiry"]) != "" || len(asSlice(filters["contractTypes"])) != 0 ||
		stringValue(filters["gameInterest"]) != "" || stringValue(filters["staffRole"]) != "" {
		return false
	}
	for _, key := range []string{"valueMin", "valueMax", "feeMin", "feeMax", "wageMin", "wageMax", "growthMin", "growthMax"} {
		if filters[key] != nil {
			return false
		}
	}
	for _, key := range []string{"euOnly", "ukIrelandOnly", "overseasOnly", "setForReleaseOnly", "notForSaleOnly", "shortlistOnly", "myClubOnly", "freeOnly", "listedOnly", "newOnly", "interestInTransfer", "interestInLoan"} {
		if filters[key] == true {
			return false
		}
	}
	if mode == "staff" && filters["recruitableOnly"] == false {
		// Allowed: just omit the recruitable predicate.
	}
	if mode == "players" && filters["recruitableOnly"] != true {
		// The default is true; false is irrelevant for players and also allowed.
	}
	if mode == "staff" && filters["recruitableOnly"] != true && filters["recruitableOnly"] != false && filters["recruitableOnly"] != nil {
		return false
	}
	if len(asSlice(request["shortlist"])) > 0 && filters["shortlistOnly"] == true {
		return false
	}
	if len(asSlice(request["secondarySorts"])) > 0 {
		return false
	}
	switch stringValue(request["sortKey"]) {
	case "", "sl", "name", "age", "ca", "pa", "value", "wage", "height", "foot", "expires", "club", "nat", "meta", "meta_pos", "metapa":
		return true
	default:
		return false
	}
}

func fastWindowQuery(a *App, request object, offset, limit int) (object, bool, error) {
	if !fastWindowEligible(request) {
		return nil, false, nil
	}
	path := a.snapshotPath()
	db, err := openSQLite(path)
	if err != nil {
		return nil, false, err
	}
	defer db.Close()
	mode := stringValue(request["mode"])
	table := "players"
	if mode == "staff" {
		table = "staff"
	}
	window, err := loadSQLRowWindow(db, table)
	if err != nil {
		return nil, false, err
	}
	filters := asObject(request["filters"])
	if filters == nil {
		filters = object{}
	}
	where := []string{"1=1"}
	args := []any{}
	gender := ""
	if mode != "staff" {
		gender = stringValue(filters["gender"])
		if gender == "" {
			switch stringValue(request["genderPreference"]) {
			case "men":
				gender = "m"
			case "women":
				gender = "v"
			}
		}
	}
	if gender == "m" || gender == "v" {
		genderCol, hasGender := window.col("gender")
		if hasGender {
			if gender == "m" {
				where = append(where, "COALESCE("+genderCol+",0) != 1")
			} else {
				where = append(where, "COALESCE("+genderCol+",0) = 1")
			}
		} else if gender == "v" {
			where = append(where, "1=0")
		}
	}
	if mode == "staff" && filters["recruitableOnly"] == true {
		col, ok := window.col(joinPath("_domain", "recruitable"))
		if !ok {
			return nil, false, nil
		}
		where = append(where, col+" = 1")
	}
	if mode == "players" {
		shortlist := asSlice(request["shortlist"])
		if len(shortlist) > 4000 {
			return nil, false, nil
		}
		visible := []string{}
		if clubCol, ok := window.col("club"); ok {
			if repCol, ok := window.col("worldRep"); ok {
				visible = append(visible, fmt.Sprintf("(COALESCE(%s,'') != '' OR COALESCE(%s,0) != 65535)", clubCol, repCol))
			}
		}
		if len(shortlist) > 0 {
			if idCol, ok := window.col("id"); ok {
				marks := make([]string, len(shortlist))
				for i, raw := range shortlist {
					marks[i] = "?"
					args = append(args, int64(asFloat(raw)))
				}
				visible = append(visible, fmt.Sprintf("%s IN (%s)", idCol, strings.Join(marks, ",")))
			} else {
				return nil, false, nil
			}
		}
		if len(visible) > 0 {
			where = append(where, "("+strings.Join(visible, " OR ")+")")
		}
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM `+quoted(table)+` WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, false, err
	}

	sortKey := stringValue(request["sortKey"])
	dir := asFloat(request["sortDir"])
	if dir == 0 {
		dir = -1
	}
	sortExpr := ""
	switch sortKey {
	case "", "sl":
	case "name":
		if col, ok := window.col("name"); ok {
			sortExpr = col
		}
	case "age":
		if col, ok := window.col(joinPath("_domain", "age")); ok {
			sortExpr = col
		} else if c2, ok := window.col("age"); ok {
			sortExpr = c2
		}
	case "ca", "pa", "value", "wage", "height", "foot", "expires":
		if col, ok := window.col(sortKey); ok {
			sortExpr = col
		}
	case "club":
		if col, ok := window.col(joinPath("_domain", "clubLabel")); ok {
			sortExpr = col
		}
	case "nat":
		if col, ok := window.col(joinPath("_domain", "nationLabel")); ok {
			sortExpr = col
		}
	case "meta_pos":
		if col, ok := window.col(joinPath("_domain", "metaPosition")); ok {
			sortExpr = col
		}
	case "meta", "metapa":
		path := joinPath("_domain", sortKey)
		position := strings.ToUpper(strings.TrimSpace(stringValue(request["metaViewPos"])))
		keyPath := sortKey + "ByPosition"
		if position != "" {
			if col, ok := window.col(joinPath(joinPath("_domain", keyPath), position)); ok {
				sortExpr = col
			}
		} else if col, ok := window.col(path); ok {
			sortExpr = col
		}
	}
	if sortKey != "" && sortKey != "sl" && sortExpr == "" {
		return nil, false, nil
	}
	order := `"rid" ASC`
	if sortExpr != "" {
		if sortKey == "name" || sortKey == "club" || sortKey == "nat" || sortKey == "foot" || sortKey == "expires" || sortKey == "meta_pos" {
			order = fmt.Sprintf("CASE WHEN %s IS NULL OR %s = '' THEN 1 ELSE 0 END ASC, %s COLLATE NOCASE %s, \"rid\" ASC",
				sortExpr, sortExpr, sortExpr, map[bool]string{true: "ASC", false: "DESC"}[dir > 0])
		} else {
			order = fmt.Sprintf("CASE WHEN %s IS NULL THEN 1 ELSE 0 END ASC, %s %s, \"rid\" ASC",
				sortExpr, sortExpr, map[bool]string{true: "ASC", false: "DESC"}[dir > 0])
		}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	rows, err := readSQLWindowRows(db, table, window, whereSQL, args, order, limit, offset)
	if err != nil {
		return nil, false, err
	}
	outRows := make([]any, len(rows))
	for i := range rows {
		outRows[i] = rows[i]
	}
	return object{"total": total, "offset": offset, "rows": outRows}, true, nil
}
