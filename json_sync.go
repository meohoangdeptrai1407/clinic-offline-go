package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type FlexInt int

func (fi *FlexInt) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" || s == `""` {
		*fi = 2000
		return nil
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		*fi = 2000
		return nil
	}
	*fi = FlexInt(n)
	return nil
}

type JSONVisitRecord struct {
	VisitDate string  `json:"visit_date"`
	Phone     string  `json:"phone"`
	FullName  string  `json:"full_name"`
	BirthYear FlexInt `json:"birth_year"`
	Address   string  `json:"address"`
	Symptoms  string  `json:"symptoms"`
	DrugsText string  `json:"drugs_text"`
	Protocol  string  `json:"protocol"`
}

type MonthlyVisitsFile struct {
	YearMonth string            `json:"year_month"`
	Count     int               `json:"count"`
	UpdatedAt string            `json:"updated_at"`
	Visits    []JSONVisitRecord `json:"visits"`
}

type JSONDrugImportRecord struct {
	ImportDate   string `json:"import_date"`
	MedicineName string `json:"medicine_name"`
	Quantity     int64  `json:"quantity"`
}

type MonthlyImportsFile struct {
	YearMonth string                 `json:"year_month"`
	Count     int                    `json:"count"`
	UpdatedAt string                 `json:"updated_at"`
	Imports   []JSONDrugImportRecord `json:"imports"`
}

func (s *Store) JSONBaseDir() string {
	return filepath.Join(filepath.Dir(s.dbPath), "json")
}

func atomicWriteJSON(destPath string, v any) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := destPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, destPath)
}

// SyncVisitMonthJSON writes data/json/YYYY/YYYY-MM.json atomically for one month.
// When a new month or new year occurs, the corresponding folder & file are created automatically.
func (s *Store) SyncVisitMonthJSON(yearMonth string) error {
	if len(yearMonth) < 7 {
		return nil
	}
	year := yearMonth[:4]
	dest := filepath.Join(s.JSONBaseDir(), year, yearMonth+".json")

	rows, err := s.db.Query(`
		SELECT visit_date, phone, full_name, birth_year, address, symptoms, drugs_text, protocol
		FROM visits
		WHERE year_month = ?
		ORDER BY visit_date ASC, id ASC
	`, yearMonth)
	if err != nil {
		return err
	}
	defer rows.Close()

	visits := make([]JSONVisitRecord, 0)
	for rows.Next() {
		var r JSONVisitRecord
		var by int
		if err := rows.Scan(&r.VisitDate, &r.Phone, &r.FullName, &by, &r.Address, &r.Symptoms, &r.DrugsText, &r.Protocol); err != nil {
			return err
		}
		r.BirthYear = FlexInt(by)
		visits = append(visits, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if len(visits) == 0 {
		_ = os.Remove(dest)
		return nil
	}

	payload := MonthlyVisitsFile{
		YearMonth: yearMonth,
		Count:     len(visits),
		UpdatedAt: time.Now().Format(time.RFC3339),
		Visits:    visits,
	}
	return atomicWriteJSON(dest, payload)
}

func (s *Store) SyncImportMonthJSON(yearMonth string) error {
	if len(yearMonth) < 7 {
		return nil
	}
	year := yearMonth[:4]
	dest := filepath.Join(s.JSONBaseDir(), "imports", year, yearMonth+".json")

	rows, err := s.db.Query(`
		SELECT di.import_date, m.name, di.quantity
		FROM drug_imports di
		JOIN medicines m ON m.id = di.medicine_id
		WHERE di.year_month = ?
		ORDER BY di.import_date ASC, di.id ASC
	`, yearMonth)
	if err != nil {
		return err
	}
	defer rows.Close()

	imports := make([]JSONDrugImportRecord, 0)
	for rows.Next() {
		var r JSONDrugImportRecord
		if err := rows.Scan(&r.ImportDate, &r.MedicineName, &r.Quantity); err != nil {
			return err
		}
		imports = append(imports, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if len(imports) == 0 {
		_ = os.Remove(dest)
		return nil
	}

	payload := MonthlyImportsFile{
		YearMonth: yearMonth,
		Count:     len(imports),
		UpdatedAt: time.Now().Format(time.RFC3339),
		Imports:   imports,
	}
	return atomicWriteJSON(dest, payload)
}

func (s *Store) SyncAllJSON() (int, error) {
	written := 0
	rows, err := s.db.Query("SELECT DISTINCT year_month FROM visits ORDER BY year_month ASC")
	if err != nil {
		return 0, err
	}
	var visitMonths []string
	for rows.Next() {
		var ym string
		if err := rows.Scan(&ym); err == nil && len(ym) >= 7 {
			visitMonths = append(visitMonths, ym)
		}
	}
	rows.Close()

	for _, ym := range visitMonths {
		if err := s.SyncVisitMonthJSON(ym); err != nil {
			return written, err
		}
		written++
	}

	impRows, err := s.db.Query("SELECT DISTINCT year_month FROM drug_imports ORDER BY year_month ASC")
	if err != nil {
		return written, err
	}
	var importMonths []string
	for impRows.Next() {
		var ym string
		if err := impRows.Scan(&ym); err == nil && len(ym) >= 7 {
			importMonths = append(importMonths, ym)
		}
	}
	impRows.Close()

	for _, ym := range importMonths {
		if err := s.SyncImportMonthJSON(ym); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

func (s *Store) CountJSONPartitionFiles() int {
	base := s.JSONBaseDir()
	count := 0
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
			count++
		}
		return nil
	})
	return count
}

// bootstrapFromJSONIfEmpty loads data/json/YYYY/YYYY-MM.json automatically when a fresh clinic.db starts up
// next to an existing data/json/ folder.
func (s *Store) bootstrapFromJSONIfEmpty() error {
	var existingVisits int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM visits").Scan(&existingVisits); err != nil {
		return err
	}
	if existingVisits > 0 {
		return nil
	}

	base := s.JSONBaseDir()
	if _, err := os.Stat(base); err != nil {
		return nil
	}

	var visitFiles []string
	var importFiles []string
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
			return nil
		}
		rel, _ := filepath.Rel(base, path)
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, "imports/") {
			importFiles = append(importFiles, path)
		} else {
			visitFiles = append(visitFiles, path)
		}
		return nil
	})

	sort.Strings(visitFiles)
	sort.Strings(importFiles)

	if len(visitFiles) == 0 && len(importFiles) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	for _, f := range visitFiles {
		raw, rErr := os.ReadFile(f)
		if rErr != nil {
			continue
		}
		var recs []JSONVisitRecord
		var wrapped MonthlyVisitsFile
		if errU := json.Unmarshal(raw, &wrapped); errU == nil && len(wrapped.Visits) > 0 {
			recs = wrapped.Visits
		} else {
			_ = json.Unmarshal(raw, &recs)
		}
		for _, r := range recs {
			if strings.TrimSpace(r.FullName) == "" && strings.TrimSpace(r.Phone) == "" {
				continue
			}
			in := VisitInput{
				VisitDate: r.VisitDate,
				Phone:     r.Phone,
				FullName:  r.FullName,
				BirthYear: int(r.BirthYear),
				Address:   r.Address,
				Symptoms:  r.Symptoms,
				DrugsText: r.DrugsText,
				Protocol:  r.Protocol,
			}
			if _, err = s.createVisitTx(tx, in); err != nil {
				return fmt.Errorf("bootstrap visit from %s: %w", f, err)
			}
		}
	}

	for _, f := range importFiles {
		raw, rErr := os.ReadFile(f)
		if rErr != nil {
			continue
		}
		var recs []JSONDrugImportRecord
		var wrapped MonthlyImportsFile
		if errU := json.Unmarshal(raw, &wrapped); errU == nil && len(wrapped.Imports) > 0 {
			recs = wrapped.Imports
		} else {
			_ = json.Unmarshal(raw, &recs)
		}
		for _, r := range recs {
			if strings.TrimSpace(r.MedicineName) == "" || r.Quantity <= 0 {
				continue
			}
			isoDate := parseDateToISO(r.ImportDate)
			ym := isoDate[:7]
			medID, mErr := s.ensureMedicineTx(tx, r.MedicineName)
			if mErr != nil {
				return mErr
			}
			if _, err = tx.Exec(
				"INSERT INTO drug_imports(import_date, year_month, medicine_id, quantity) VALUES (?, ?, ?, ?)",
				isoDate, ym, medID, r.Quantity,
			); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// ImportVisitsFromJSONFile imports an exported flat JSON array of visits (e.g. from Chrome live export)
// and immediately partitions them into data/json/YYYY/YYYY-MM.json!
func (s *Store) ImportVisitsFromJSONFile(jsonPath string) (int, int, error) {
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		return 0, 0, err
	}
	var recs []JSONVisitRecord
	if err := json.Unmarshal(raw, &recs); err != nil {
		var wrapped MonthlyVisitsFile
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil {
			return 0, 0, err
		}
		recs = wrapped.Visits
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	imported := 0
	skipped := 0
	for _, r := range recs {
		if strings.TrimSpace(r.FullName) == "" && strings.TrimSpace(r.Phone) == "" {
			skipped++
			continue
		}
		in := VisitInput{
			VisitDate: r.VisitDate,
			Phone:     r.Phone,
			FullName:  r.FullName,
			BirthYear: int(r.BirthYear),
			Address:   r.Address,
			Symptoms:  r.Symptoms,
			DrugsText: r.DrugsText,
			Protocol:  r.Protocol,
		}
		if _, err = s.createVisitTx(tx, in); err != nil {
			return 0, 0, err
		}
		imported++
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, err
	}
	if _, err = s.SyncAllJSON(); err != nil {
		return imported, skipped, err
	}
	// Flush WAL completely into clinic.db so the single .db file is 100% self-contained & portable
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	_, _ = s.db.Exec("VACUUM;")
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return imported, skipped, nil
}

func (s *Store) ImportDrugImportsFromJSONFile(jsonPath string) (int, error) {
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		return 0, err
	}
	var rawItems []map[string]any
	if err := json.Unmarshal(raw, &rawItems); err != nil {
		return 0, err
	}
	if len(rawItems) == 0 {
		return 0, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	count := 0
	for _, m := range rawItems {
		name, _ := m["name"].(string)
		if name == "" {
			name, _ = m["medicine_name"].(string)
		}
		dateStr, _ := m["date"].(string)
		if dateStr == "" {
			dateStr, _ = m["import_date"].(string)
		}
		var qty int64
		switch v := m["quantity"].(type) {
		case float64:
			qty = int64(v)
		case int64:
			qty = v
		}
		name = cleanSpaces(name)
		if name == "" || qty <= 0 {
			continue
		}
		isoDate := parseDateToISO(dateStr)
		ym := isoDate[:7]
		medID, mErr := s.ensureMedicineTx(tx, name)
		if mErr != nil {
			return 0, mErr
		}
		if _, err = tx.Exec(
			"INSERT INTO drug_imports(import_date, year_month, medicine_id, quantity) VALUES (?, ?, ?, ?)",
			isoDate, ym, medID, qty,
		); err != nil {
			return 0, err
		}
		count++
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	_, _ = s.SyncAllJSON()
	return count, nil
}

func (s *Store) getVisitYearMonth(id int64) string {
	var ym sql.NullString
	_ = s.db.QueryRow("SELECT year_month FROM visits WHERE id = ?", id).Scan(&ym)
	return ym.String
}

func (s *Store) getImportYearMonth(id int64) string {
	var ym sql.NullString
	_ = s.db.QueryRow("SELECT year_month FROM drug_imports WHERE id = ?", id).Scan(&ym)
	return ym.String
}
