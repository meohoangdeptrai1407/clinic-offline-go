package main

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	_ "modernc.org/sqlite"
)

type Store struct {
	db     *sql.DB
	dbPath string
}

type Location struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	NameNorm string `json:"name_norm"`
	Category string `json:"category"`
}

type Medicine struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	NameNorm string `json:"name_norm"`
	IsActive int    `json:"is_active"`
}

type Patient struct {
	ID             int64    `json:"id"`
	FullName       string   `json:"full_name"`
	Phone          string   `json:"phone"`
	BirthYear      int      `json:"birth_year"`
	Address        string   `json:"address"`
	VisitCount     int64    `json:"visit_count"`
	LastVisitDate  string   `json:"last_visit_date"`
	LastSymptoms   string   `json:"last_symptoms"`
	LastDrugsText  string   `json:"last_drugs_text"`
	LastProtocol   string   `json:"last_protocol"`
	RecentSymptoms []string `json:"recent_symptoms"`
}

type DrugCombo struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	Items     []ComboItem `json:"items"`
	SortOrder int         `json:"sort_order"`
}

type MinedCombo struct {
	Label      string      `json:"label"`
	Items      []ComboItem `json:"items"`
	Count      int         `json:"count"`
	Percentage float64     `json:"percentage"`
}

type SymptomKeyword struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Category  string `json:"category"`
	SortOrder int    `json:"sort_order"`
	IsAuto    int    `json:"is_auto"`
}

type MinedSymptomKeyword struct {
	Label      string `json:"label"`
	Category   string `json:"category"`
	Count      int    `json:"count"`
	InKeywords bool   `json:"in_keywords"`
}

type VisitInput struct {
	VisitDate string `json:"visit_date"`
	Phone     string `json:"phone"`
	FullName  string `json:"full_name"`
	BirthYear int    `json:"birth_year"`
	Address   string `json:"address"`
	Symptoms  string `json:"symptoms"`
	DrugsText string `json:"drugs_text"`
	Protocol  string `json:"protocol"`
}

type VisitRow struct {
	ID        int64  `json:"id"`
	PatientID int64  `json:"patient_id"`
	VisitDate string `json:"visit_date"`
	Phone     string `json:"phone"`
	FullName  string `json:"full_name"`
	BirthYear int    `json:"birth_year"`
	Address   string `json:"address"`
	Symptoms  string `json:"symptoms"`
	DrugsText string `json:"drugs_text"`
	Protocol  string `json:"protocol"`
}

type VisitsPage struct {
	Items []VisitRow `json:"items"`
	Total int64      `json:"total"`
}

type RecentImport struct {
	ID           int64  `json:"id"`
	ImportDate   string `json:"import_date"`
	MedicineName string `json:"medicine_name"`
	Quantity     int64  `json:"quantity"`
}

type DrugTotal struct {
	MedicineID    int64  `json:"medicine_id"`
	MedicineName  string `json:"medicine_name"`
	TotalQuantity int64  `json:"total_quantity"`
}

type DrugBalance struct {
	MedicineID   int64  `json:"medicine_id"`
	MedicineName string `json:"medicine_name"`
	TotalImport  int64  `json:"total_import"`
	TotalExport  int64  `json:"total_export"`
	Remainder    int64  `json:"remainder"`
}

type SystemInfo struct {
	Engine             string `json:"engine"`
	DBPath             string `json:"db_path"`
	JSONDir            string `json:"json_dir"`
	JSONFileCount      int    `json:"json_file_count"`
	HasEncryptedBundle bool   `json:"has_encrypted_bundle"`
	PatientCount       int64  `json:"patient_count"`
	VisitCount         int64  `json:"visit_count"`
	PrescriptionCount  int64  `json:"prescription_count"`
	LocationCount      int64  `json:"location_count"`
}

var multiSpaceRe = regexp.MustCompile(`\s+`)
// Global parser: matches BOTH multiline AND same-line space-separated drugs
// e.g. "Cefalexin (viên) x 15 Meloxicam (viên) x 10 Panadol (viên) x 10"
var drugGlobalRe = regexp.MustCompile(`(?i)([^\n]+?)\s+x\s*(\d+)(?:\s*(?:viên|vien|gói|goi|chai|cuộn|cuon|tuýp|tuyp|ống|ong|hộp|hop|lọ|lo|v)\b)?`)
var leadingSepRe = regexp.MustCompile(`^[\s,;:\-\/\.\+]+`)

func cleanSpaces(s string) string {
	return strings.TrimSpace(multiSpaceRe.ReplaceAllString(s, " "))
}

func normalizeVi(s string) string {
	s = strings.ReplaceAll(s, "đ", "d")
	s = strings.ReplaceAll(s, "Đ", "D")
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(cleanSpaces(out))
}

func parseDateToISO(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Now().Format("2006-01-02")
	}
	// Already ISO YYYY-MM-DD
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	// dd/MM/yyyy or d/M/yyyy
	if strings.Contains(s, "/") {
		parts := strings.Split(strings.Split(s, " ")[0], "/")
		if len(parts) == 3 {
			d, err1 := strconv.Atoi(parts[0])
			m, err2 := strconv.Atoi(parts[1])
			y, err3 := strconv.Atoi(parts[2])
			if err1 == nil && err2 == nil && err3 == nil {
				if y < 100 {
					y += 2000
				}
				return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
			}
		}
	}
	return time.Now().Format("2006-01-02")
}

type ParsedDrug struct {
	Name     string
	Quantity int64
}

func parseDrugLines(raw string) []ParsedDrug {
	var res []ParsedDrug
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.EqualFold(line, "Không") || strings.EqualFold(line, "Khong") || strings.EqualFold(line, "K") {
			continue
		}
		matches := drugGlobalRe.FindAllStringSubmatch(line, -1)
		for _, m := range matches {
			if len(m) < 3 {
				continue
			}
			name := cleanSpaces(leadingSepRe.ReplaceAllString(m[1], ""))
			qty, err := strconv.ParseInt(m[2], 10, 64)
			if err != nil || qty <= 0 || name == "" {
				continue
			}
			if strings.EqualFold(name, "Không") || strings.EqualFold(name, "Khong") || strings.EqualFold(name, "K") {
				continue
			}
			res = append(res, ParsedDrug{Name: name, Quantity: qty})
		}
	}
	return res
}

func resolveDBPath(customPath string) (string, error) {
	if customPath != "" {
		if err := os.MkdirAll(filepath.Dir(customPath), 0755); err != nil {
			return "", err
		}
		return customPath, nil
	}
	exePath, err := os.Executable()
	if err == nil {
		portableDir := filepath.Join(filepath.Dir(exePath), "data")
		if mkErr := os.MkdirAll(portableDir, 0755); mkErr == nil {
			testFile := filepath.Join(portableDir, ".write_check")
			if wErr := os.WriteFile(testFile, []byte("ok"), 0644); wErr == nil {
				_ = os.Remove(testFile)
				return filepath.Join(portableDir, "clinic.db"), nil
			}
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "clinic.db", nil
	}
	fallbackDir := filepath.Join(cfgDir, "ClinicOfflineGo")
	if err := os.MkdirAll(fallbackDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(fallbackDir, "clinic.db"), nil
}

func OpenStore(customPath string) (*Store, error) {
	dbPath, err := resolveDBPath(customPath)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // Optimal for SQLite single-writer safety

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA cache_size = -16000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("pragma %s failed: %w", p, err)
		}
	}

	s := &Store{db: db, dbPath: dbPath}
	if err := s.migrateAndSeed(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.bootstrapFromJSONIfEmpty(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return s.db.Close()
}

func (s *Store) migrateAndSeed() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version;").Scan(&version); err != nil {
		return err
	}
	if version < 1 {
		if err := s.migrateV1(); err != nil {
			return err
		}
		version = 1
	}
	if version < 2 {
		if err := s.migrateV2(); err != nil {
			return err
		}
		version = 2
	}
	if version < 3 {
		if err := s.migrateV3(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) migrateV3() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.Exec(`
		CREATE TABLE IF NOT EXISTS symptom_keywords (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			kind TEXT NOT NULL,
			label TEXT NOT NULL,
			label_norm TEXT NOT NULL,
			category TEXT NOT NULL DEFAULT 'organ',
			sort_order INTEGER NOT NULL DEFAULT 100,
			is_auto INTEGER NOT NULL DEFAULT 0,
			is_hidden INTEGER NOT NULL DEFAULT 0,
			UNIQUE(kind, label_norm)
		);
	`)
	if err != nil {
		return err
	}

	var existing int
	_ = tx.QueryRow("SELECT COUNT(*) FROM symptom_keywords").Scan(&existing)
	if existing == 0 {
		stmt, prepErr := tx.Prepare(`
			INSERT OR IGNORE INTO symptom_keywords(kind, label, label_norm, category, sort_order, is_auto, is_hidden)
			VALUES (?, ?, ?, ?, ?, 0, 0)
		`)
		if prepErr != nil {
			err = prepErr
			return err
		}
		for _, kw := range defaultSymptomKeywords {
			if _, err = stmt.Exec(kw.Kind, kw.Label, normalizeVi(kw.Label), kw.Category, kw.SortOrder); err != nil {
				stmt.Close()
				return err
			}
		}
		stmt.Close()
	}

	if _, err = tx.Exec("PRAGMA user_version = 3;"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrateV2() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.Exec(`
		CREATE TABLE IF NOT EXISTS drug_combos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			items_json TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 100
		);
	`)
	if err != nil {
		return err
	}

	var existing int
	_ = tx.QueryRow("SELECT COUNT(*) FROM drug_combos").Scan(&existing)
	if existing == 0 {
		stmt, pErr := tx.Prepare("INSERT OR IGNORE INTO drug_combos(name, items_json, sort_order) VALUES (?, ?, ?)")
		if pErr != nil {
			err = pErr
			return err
		}
		for _, c := range defaultDrugCombos {
			b, _ := json.Marshal(c.Items)
			if _, err = stmt.Exec(c.Name, string(b), c.SortOrder); err != nil {
				_ = stmt.Close()
				return err
			}
		}
		_ = stmt.Close()
	}

	if _, err = tx.Exec("PRAGMA user_version = 2;"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrateV1() error {

	schema := `
	CREATE TABLE IF NOT EXISTS locations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		name_norm TEXT NOT NULL,
		category TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_locations_norm ON locations(name_norm);

	CREATE TABLE IF NOT EXISTS medicines (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		name_norm TEXT NOT NULL UNIQUE,
		is_active INTEGER NOT NULL DEFAULT 1
	);
	CREATE INDEX IF NOT EXISTS idx_medicines_norm ON medicines(name_norm);

	CREATE TABLE IF NOT EXISTS patients (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		full_name TEXT NOT NULL,
		full_name_norm TEXT NOT NULL,
		phone TEXT NOT NULL,
		birth_year INTEGER NOT NULL DEFAULT 2000,
		address TEXT NOT NULL DEFAULT 'Không',
		address_norm TEXT NOT NULL DEFAULT 'khong',
		created_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime'))
	);
	CREATE INDEX IF NOT EXISTS idx_patients_phone ON patients(phone);
	CREATE INDEX IF NOT EXISTS idx_patients_name_norm ON patients(full_name_norm);

	CREATE TABLE IF NOT EXISTS visits (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		patient_id INTEGER NOT NULL,
		visit_date TEXT NOT NULL,
		year_month TEXT NOT NULL,
		phone TEXT NOT NULL,
		full_name TEXT NOT NULL,
		full_name_norm TEXT NOT NULL,
		birth_year INTEGER NOT NULL DEFAULT 2000,
		address TEXT NOT NULL DEFAULT 'Không',
		address_norm TEXT NOT NULL DEFAULT 'khong',
		symptoms TEXT NOT NULL DEFAULT 'Không',
		drugs_text TEXT NOT NULL DEFAULT 'Không',
		drugs_norm TEXT NOT NULL DEFAULT 'khong',
		protocol TEXT NOT NULL DEFAULT 'Không',
		updated_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
		FOREIGN KEY (patient_id) REFERENCES patients(id)
	);
	CREATE INDEX IF NOT EXISTS idx_visits_date ON visits(visit_date DESC, id DESC);
	CREATE INDEX IF NOT EXISTS idx_visits_ym ON visits(year_month);
	CREATE INDEX IF NOT EXISTS idx_visits_name_norm ON visits(full_name_norm);
	CREATE INDEX IF NOT EXISTS idx_visits_phone ON visits(phone);

	CREATE TABLE IF NOT EXISTS prescription_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		visit_id INTEGER NOT NULL,
		medicine_id INTEGER NOT NULL,
		quantity INTEGER NOT NULL,
		visit_date TEXT NOT NULL,
		year_month TEXT NOT NULL,
		FOREIGN KEY (visit_id) REFERENCES visits(id) ON DELETE CASCADE,
		FOREIGN KEY (medicine_id) REFERENCES medicines(id)
	);
	-- Covering Index for date-range export queries & remainder CTE
	CREATE INDEX IF NOT EXISTS idx_presc_date_cover ON prescription_items(visit_date, medicine_id, quantity);
	CREATE INDEX IF NOT EXISTS idx_presc_visit ON prescription_items(visit_id);

	CREATE TABLE IF NOT EXISTS drug_imports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		import_date TEXT NOT NULL,
		year_month TEXT NOT NULL,
		medicine_id INTEGER NOT NULL,
		quantity INTEGER NOT NULL,
		created_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
		FOREIGN KEY (medicine_id) REFERENCES medicines(id)
	);
	-- Covering Index for date-range import queries & remainder CTE
	CREATE INDEX IF NOT EXISTS idx_import_date_cover ON drug_imports(import_date, medicine_id, quantity);

	CREATE TABLE IF NOT EXISTS monthly_drug_stats (
		year_month TEXT NOT NULL,
		medicine_id INTEGER NOT NULL,
		total_import INTEGER NOT NULL DEFAULT 0,
		total_export INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (year_month, medicine_id),
		FOREIGN KEY (medicine_id) REFERENCES medicines(id)
	);

	-- Auto-maintain monthly_drug_stats on every prescription/import write
	CREATE TRIGGER IF NOT EXISTS trg_presc_insert AFTER INSERT ON prescription_items
	BEGIN
		INSERT INTO monthly_drug_stats(year_month, medicine_id, total_import, total_export)
		VALUES (NEW.year_month, NEW.medicine_id, 0, NEW.quantity)
		ON CONFLICT(year_month, medicine_id)
		DO UPDATE SET total_export = total_export + NEW.quantity;
	END;

	CREATE TRIGGER IF NOT EXISTS trg_presc_delete AFTER DELETE ON prescription_items
	BEGIN
		UPDATE monthly_drug_stats
		SET total_export = total_export - OLD.quantity
		WHERE year_month = OLD.year_month AND medicine_id = OLD.medicine_id;
	END;

	CREATE TRIGGER IF NOT EXISTS trg_import_insert AFTER INSERT ON drug_imports
	BEGIN
		INSERT INTO monthly_drug_stats(year_month, medicine_id, total_import, total_export)
		VALUES (NEW.year_month, NEW.medicine_id, NEW.quantity, 0)
		ON CONFLICT(year_month, medicine_id)
		DO UPDATE SET total_import = total_import + NEW.quantity;
	END;

	CREATE TRIGGER IF NOT EXISTS trg_import_delete AFTER DELETE ON drug_imports
	BEGIN
		UPDATE monthly_drug_stats
		SET total_import = total_import - OLD.quantity
		WHERE year_month = OLD.year_month AND medicine_id = OLD.medicine_id;
	END;
	`

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if _, err = tx.Exec(schema); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}

	locStmt, err := tx.Prepare("INSERT OR IGNORE INTO locations(name, name_norm, category) VALUES (?, ?, ?)")
	if err != nil {
		return err
	}
	for _, loc := range defaultLocations {
		if _, err = locStmt.Exec(loc.Name, normalizeVi(loc.Name), loc.Category); err != nil {
			_ = locStmt.Close()
			return err
		}
	}
	_ = locStmt.Close()

	medStmt, err := tx.Prepare("INSERT OR IGNORE INTO medicines(name, name_norm, is_active) VALUES (?, ?, 1)")
	if err != nil {
		return err
	}
	for _, m := range defaultMedicines {
		cleaned := cleanSpaces(m)
		if _, err = medStmt.Exec(cleaned, normalizeVi(cleaned)); err != nil {
			_ = medStmt.Close()
			return err
		}
	}
	_ = medStmt.Close()

	if _, err = tx.Exec("PRAGMA user_version = 1;"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ensureMedicineTx(tx *sql.Tx, name string) (int64, error) {
	cleaned := cleanSpaces(name)
	normName := normalizeVi(cleaned)
	var id int64
	err := tx.QueryRow("SELECT id FROM medicines WHERE name_norm = ?", normName).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.Exec("INSERT INTO medicines(name, name_norm, is_active) VALUES (?, ?, 1)", cleaned, normName)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) upsertPatientTx(tx *sql.Tx, fullName, phone string, birthYear int, address string) (int64, error) {
	nameClean := cleanSpaces(fullName)
	nameNorm := normalizeVi(nameClean)
	phoneClean := strings.TrimSpace(phone)
	addrClean := cleanSpaces(address)
	if addrClean == "" {
		addrClean = "Không"
	}
	addrNorm := normalizeVi(addrClean)

	var id int64
	err := tx.QueryRow(
		"SELECT id FROM patients WHERE phone = ? AND full_name_norm = ? LIMIT 1",
		phoneClean, nameNorm,
	).Scan(&id)
	if err == nil {
		_, err = tx.Exec(
			"UPDATE patients SET full_name = ?, birth_year = ?, address = ?, address_norm = ? WHERE id = ?",
			nameClean, birthYear, addrClean, addrNorm, id,
		)
		return id, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.Exec(
		"INSERT INTO patients(full_name, full_name_norm, phone, birth_year, address, address_norm) VALUES (?, ?, ?, ?, ?, ?)",
		nameClean, nameNorm, phoneClean, birthYear, addrClean, addrNorm,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListLocations() ([]Location, error) {
	rows, err := s.db.Query("SELECT id, name, name_norm, category FROM locations ORDER BY id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Location, 0, 104)
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.ID, &l.Name, &l.NameNorm, &l.Category); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) ListMedicines() ([]Medicine, error) {
	rows, err := s.db.Query("SELECT id, name, name_norm, is_active FROM medicines ORDER BY name ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Medicine, 0, 64)
	for rows.Next() {
		var m Medicine
		if err := rows.Scan(&m.ID, &m.Name, &m.NameNorm, &m.IsActive); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AddMedicine(name string) (int64, error) {
	cleaned := cleanSpaces(name)
	if cleaned == "" {
		return 0, errors.New("tên thuốc không được để trống")
	}
	normName := normalizeVi(cleaned)
	res, err := s.db.Exec("INSERT INTO medicines(name, name_norm, is_active) VALUES (?, ?, 1)", cleaned, normName)
	if err != nil {
		return 0, fmt.Errorf("thuốc '%s' đã tồn tại hoặc lỗi dữ liệu", cleaned)
	}
	return res.LastInsertId()
}

func (s *Store) RenameMedicine(id int64, name string) error {
	cleaned := cleanSpaces(name)
	if cleaned == "" {
		return errors.New("tên thuốc không được để trống")
	}
	_, err := s.db.Exec("UPDATE medicines SET name = ?, name_norm = ? WHERE id = ?", cleaned, normalizeVi(cleaned), id)
	return err
}

func (s *Store) SearchPatients(query string) ([]Patient, error) {
	qNorm := "%" + normalizeVi(query) + "%"
	qRaw := "%" + strings.TrimSpace(query) + "%"
	rows, err := s.db.Query(`
		SELECT
			p.id,
			p.full_name,
			p.phone,
			p.birth_year,
			p.address,
			(SELECT COUNT(*) FROM visits v WHERE v.patient_id = p.id) AS visit_count,
			COALESCE((SELECT v.visit_date FROM visits v WHERE v.patient_id = p.id ORDER BY v.visit_date DESC, v.id DESC LIMIT 1), '') AS last_date,
			COALESCE((SELECT v.symptoms FROM visits v WHERE v.patient_id = p.id ORDER BY v.visit_date DESC, v.id DESC LIMIT 1), '') AS last_sym,
			COALESCE((SELECT v.drugs_text FROM visits v WHERE v.patient_id = p.id ORDER BY v.visit_date DESC, v.id DESC LIMIT 1), '') AS last_drugs,
			COALESCE((SELECT v.protocol FROM visits v WHERE v.patient_id = p.id ORDER BY v.visit_date DESC, v.id DESC LIMIT 1), '') AS last_proto
		FROM patients p
		WHERE p.full_name_norm LIKE ? OR p.phone LIKE ?
		ORDER BY last_date DESC, p.id DESC
		LIMIT 20
	`, qNorm, qRaw)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Patient, 0)
	for rows.Next() {
		var p Patient
		if err := rows.Scan(
			&p.ID, &p.FullName, &p.Phone, &p.BirthYear, &p.Address,
			&p.VisitCount, &p.LastVisitDate, &p.LastSymptoms, &p.LastDrugsText, &p.LastProtocol,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Populate up to 6 recent distinct non-empty symptoms per matched patient (for smart TK & recent organ chips)
	for i := range out {
		sRows, sErr := s.db.Query(`
			SELECT symptoms FROM visits
			WHERE patient_id = ? AND TRIM(COALESCE(symptoms, '')) != '' AND LOWER(TRIM(symptoms)) != 'không'
			ORDER BY visit_date DESC, id DESC
			LIMIT 10
		`, out[i].ID)
		if sErr != nil {
			continue
		}
		seen := make(map[string]bool)
		rec := make([]string, 0, 6)
		for sRows.Next() {
			var sym string
			if err := sRows.Scan(&sym); err == nil {
				sym = strings.TrimSpace(sym)
				key := normalizeVi(sym)
				if sym != "" && key != "khong" && !seen[key] {
					seen[key] = true
					rec = append(rec, sym)
					if len(rec) >= 6 {
						break
					}
				}
			}
		}
		sRows.Close()
		out[i].RecentSymptoms = rec
	}
	return out, nil
}

func (s *Store) ListDrugCombos() ([]DrugCombo, error) {
	rows, err := s.db.Query("SELECT id, name, items_json, sort_order FROM drug_combos ORDER BY sort_order ASC, id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DrugCombo, 0)
	for rows.Next() {
		var c DrugCombo
		var raw string
		if err := rows.Scan(&c.ID, &c.Name, &raw, &c.SortOrder); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &c.Items)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveDrugCombo(id int64, name string, items []ComboItem, sortOrder int) (int64, error) {
	cleaned := cleanSpaces(name)
	if cleaned == "" {
		return 0, errors.New("tên combo không được để trống")
	}
	validItems := make([]ComboItem, 0, len(items))
	for _, it := range items {
		mn := cleanSpaces(it.MedicineName)
		if mn != "" && it.Quantity > 0 {
			validItems = append(validItems, ComboItem{MedicineName: mn, Quantity: it.Quantity})
		}
	}
	if len(validItems) == 0 {
		return 0, errors.New("combo phải có ít nhất 1 loại thuốc với số lượng > 0")
	}
	if sortOrder <= 0 {
		sortOrder = 50
	}
	b, err := json.Marshal(validItems)
	if err != nil {
		return 0, err
	}
	if id > 0 {
		_, err = s.db.Exec("UPDATE drug_combos SET name = ?, items_json = ?, sort_order = ? WHERE id = ?", cleaned, string(b), sortOrder, id)
		return id, err
	}
	res, err := s.db.Exec("INSERT INTO drug_combos(name, items_json, sort_order) VALUES (?, ?, ?)", cleaned, string(b), sortOrder)
	if err != nil {
		return 0, fmt.Errorf("combo '%s' đã tồn tại hoặc lỗi dữ liệu", cleaned)
	}
	return res.LastInsertId()
}

func (s *Store) DeleteDrugCombo(id int64) error {
	_, err := s.db.Exec("DELETE FROM drug_combos WHERE id = ?", id)
	return err
}

func (s *Store) MineTopCombos(limit int) ([]MinedCombo, error) {
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT p.visit_id, m.name, p.quantity
		FROM prescription_items p
		JOIN medicines m ON m.id = p.medicine_id
		ORDER BY p.visit_id ASC, m.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	visitAgg := map[int64]map[string]int64{}
	for rows.Next() {
		var vid int64
		var mname string
		var qty int64
		if err := rows.Scan(&vid, &mname, &qty); err != nil {
			return nil, err
		}
		if visitAgg[vid] == nil {
			visitAgg[vid] = map[string]int64{}
		}
		visitAgg[vid][mname] += qty
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	totalVisits := len(visitAgg)
	if totalVisits == 0 {
		return []MinedCombo{}, nil
	}

	type comboAcc struct {
		items []ComboItem
		count int
	}
	counts := map[string]*comboAcc{}
	for _, mMap := range visitAgg {
		names := make([]string, 0, len(mMap))
		for n := range mMap {
			names = append(names, n)
		}
		sort.Strings(names)
		items := make([]ComboItem, 0, len(names))
		parts := make([]string, 0, len(names))
		for _, n := range names {
			q := mMap[n]
			items = append(items, ComboItem{MedicineName: n, Quantity: q})
			parts = append(parts, fmt.Sprintf("%s x %d", n, q))
		}
		key := strings.Join(parts, " + ")
		if acc, ok := counts[key]; ok {
			acc.count++
		} else {
			counts[key] = &comboAcc{items: items, count: 1}
		}
	}

	list := make([]MinedCombo, 0, len(counts))
	for key, acc := range counts {
		if acc.count < 2 {
			continue
		}
		pct := float64(acc.count) * 100.0 / float64(totalVisits)
		list = append(list, MinedCombo{
			Label:      key,
			Items:      acc.items,
			Count:      acc.count,
			Percentage: float64(int(pct*10+0.5)) / 10.0,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Label < list[j].Label
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (s *Store) CreateVisit(in VisitInput) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	visitID, err := s.createVisitTx(tx, in)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	ym := parseDateToISO(in.VisitDate)[:7]
	_ = s.SyncVisitMonthJSON(ym)
	s.AutoLearnSymptomKeywords(in.Symptoms)
	return visitID, nil
}

func (s *Store) createVisitTx(tx *sql.Tx, in VisitInput) (int64, error) {
	visitDate := parseDateToISO(in.VisitDate)
	ym := visitDate[:7]
	if in.BirthYear <= 0 {
		in.BirthYear = 2000
	}
	if strings.TrimSpace(in.Address) == "" {
		in.Address = "Không"
	}
	if strings.TrimSpace(in.Symptoms) == "" {
		in.Symptoms = "Không"
	}
	if strings.TrimSpace(in.DrugsText) == "" {
		in.DrugsText = "Không"
	}
	if strings.TrimSpace(in.Protocol) == "" {
		in.Protocol = "Không"
	}

	patientID, err := s.upsertPatientTx(tx, in.FullName, in.Phone, in.BirthYear, in.Address)
	if err != nil {
		return 0, err
	}

	nameClean := cleanSpaces(in.FullName)
	addrClean := cleanSpaces(in.Address)
	res, err := tx.Exec(`
		INSERT INTO visits(
			patient_id, visit_date, year_month, phone, full_name, full_name_norm,
			birth_year, address, address_norm, symptoms, drugs_text, drugs_norm, protocol
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		patientID, visitDate, ym, strings.TrimSpace(in.Phone),
		nameClean, normalizeVi(nameClean), in.BirthYear,
		addrClean, normalizeVi(addrClean),
		strings.TrimSpace(in.Symptoms), strings.TrimSpace(in.DrugsText), normalizeVi(in.DrugsText),
		strings.TrimSpace(in.Protocol),
	)
	if err != nil {
		return 0, err
	}
	visitID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	for _, d := range parseDrugLines(in.DrugsText) {
		medID, err := s.ensureMedicineTx(tx, d.Name)
		if err != nil {
			return 0, err
		}
		if _, err = tx.Exec(
			"INSERT INTO prescription_items(visit_id, medicine_id, quantity, visit_date, year_month) VALUES (?, ?, ?, ?, ?)",
			visitID, medID, d.Quantity, visitDate, ym,
		); err != nil {
			return 0, err
		}
	}
	return visitID, nil
}

func (s *Store) UpdateVisit(id int64, in VisitInput) error {
	oldYM := s.getVisitYearMonth(id)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	visitDate := parseDateToISO(in.VisitDate)
	ym := visitDate[:7]
	if in.BirthYear <= 0 {
		in.BirthYear = 2000
	}
	nameClean := cleanSpaces(in.FullName)
	addrClean := cleanSpaces(in.Address)
	if addrClean == "" {
		addrClean = "Không"
	}

	patientID, err := s.upsertPatientTx(tx, nameClean, in.Phone, in.BirthYear, addrClean)
	if err != nil {
		return err
	}

	if _, err = tx.Exec(`
		UPDATE visits
		SET patient_id = ?, visit_date = ?, year_month = ?, phone = ?, full_name = ?, full_name_norm = ?,
			birth_year = ?, address = ?, address_norm = ?, symptoms = ?, drugs_text = ?, drugs_norm = ?,
			protocol = ?, updated_at = datetime('now', 'localtime')
		WHERE id = ?
	`,
		patientID, visitDate, ym, strings.TrimSpace(in.Phone), nameClean, normalizeVi(nameClean),
		in.BirthYear, addrClean, normalizeVi(addrClean),
		strings.TrimSpace(in.Symptoms), strings.TrimSpace(in.DrugsText), normalizeVi(in.DrugsText),
		strings.TrimSpace(in.Protocol), id,
	); err != nil {
		return err
	}

	// Delete old prescription items (trigger subtracts old export counts), then re-insert (trigger adds new)
	if _, err = tx.Exec("DELETE FROM prescription_items WHERE visit_id = ?", id); err != nil {
		return err
	}
	for _, d := range parseDrugLines(in.DrugsText) {
		medID, err := s.ensureMedicineTx(tx, d.Name)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(
			"INSERT INTO prescription_items(visit_id, medicine_id, quantity, visit_date, year_month) VALUES (?, ?, ?, ?, ?)",
			id, medID, d.Quantity, visitDate, ym,
		); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	_ = s.SyncVisitMonthJSON(ym)
	if oldYM != "" && oldYM != ym {
		_ = s.SyncVisitMonthJSON(oldYM)
	}
	s.AutoLearnSymptomKeywords(in.Symptoms)
	return nil
}

func (s *Store) DeleteVisit(id int64) error {
	oldYM := s.getVisitYearMonth(id)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	// Explicit delete ensures AFTER DELETE trigger fires reliably
	if _, err = tx.Exec("DELETE FROM prescription_items WHERE visit_id = ?", id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM visits WHERE id = ?", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if oldYM != "" {
		_ = s.SyncVisitMonthJSON(oldYM)
	}
	return nil
}

func (s *Store) ListVisits(query, fromDate, toDate string, page, pageSize int) (VisitsPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100000 {
		pageSize = 50
	}

	where := []string{"1=1"}
	args := []any{}

	if strings.TrimSpace(fromDate) != "" {
		where = append(where, "visit_date >= ?")
		args = append(args, parseDateToISO(fromDate))
	}
	if strings.TrimSpace(toDate) != "" {
		where = append(where, "visit_date <= ?")
		args = append(args, parseDateToISO(toDate))
	}
	if strings.TrimSpace(query) != "" {
		terms := strings.Fields(normalizeVi(query))
		for _, term := range terms {
			like := "%" + term + "%"
			where = append(where, "(full_name_norm LIKE ? OR phone LIKE ? OR address_norm LIKE ? OR drugs_norm LIKE ? OR symptoms LIKE ?)")
			args = append(args, like, like, like, like, "%"+term+"%")
		}
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM visits WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return VisitsPage{}, err
	}

	offset := (page - 1) * pageSize
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := s.db.Query(`
		SELECT id, patient_id, visit_date, phone, full_name, birth_year, address, symptoms, drugs_text, protocol
		FROM visits
		WHERE `+whereSQL+`
		ORDER BY visit_date DESC, id DESC
		LIMIT ? OFFSET ?
	`, listArgs...)
	if err != nil {
		return VisitsPage{}, err
	}
	defer rows.Close()

	items := make([]VisitRow, 0, pageSize)
	for rows.Next() {
		var v VisitRow
		if err := rows.Scan(
			&v.ID, &v.PatientID, &v.VisitDate, &v.Phone, &v.FullName,
			&v.BirthYear, &v.Address, &v.Symptoms, &v.DrugsText, &v.Protocol,
		); err != nil {
			return VisitsPage{}, err
		}
		items = append(items, v)
	}
	return VisitsPage{Items: items, Total: total}, rows.Err()
}

func (s *Store) ImportDrugsBatch(importDate, rawText string) (int, error) {
	items := parseDrugLines(rawText)
	if len(items) == 0 {
		return 0, errors.New("không nhận diện được dòng thuốc hợp lệ (cần đúng định dạng: Tên thuốc x Số lượng)")
	}
	isoDate := parseDateToISO(importDate)
	ym := isoDate[:7]

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	for _, it := range items {
		medID, err := s.ensureMedicineTx(tx, it.Name)
		if err != nil {
			return 0, err
		}
		if _, err = tx.Exec(
			"INSERT INTO drug_imports(import_date, year_month, medicine_id, quantity) VALUES (?, ?, ?, ?)",
			isoDate, ym, medID, it.Quantity,
		); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	_ = s.SyncImportMonthJSON(ym)
	return len(items), nil
}

func (s *Store) ListRecentImports(limit int) ([]RecentImport, error) {
	if limit <= 0 || limit > 200 {
		limit = 40
	}
	rows, err := s.db.Query(`
		SELECT di.id, di.import_date, m.name, di.quantity
		FROM drug_imports di
		JOIN medicines m ON m.id = di.medicine_id
		ORDER BY di.import_date DESC, di.id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RecentImport, 0)
	for rows.Next() {
		var r RecentImport
		if err := rows.Scan(&r.ID, &r.ImportDate, &r.MedicineName, &r.Quantity); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteDrugImport(id int64) error {
	oldYM := s.getImportYearMonth(id)
	if _, err := s.db.Exec("DELETE FROM drug_imports WHERE id = ?", id); err != nil {
		return err
	}
	if oldYM != "" {
		_ = s.SyncImportMonthJSON(oldYM)
	}
	return nil
}

func (s *Store) DrugExportTotals(startDate, endDate string) ([]DrugTotal, error) {
	rows, err := s.db.Query(`
		SELECT m.id, m.name, SUM(p.quantity) AS total_qty
		FROM prescription_items p
		JOIN medicines m ON m.id = p.medicine_id
		WHERE p.visit_date BETWEEN ? AND ?
		GROUP BY m.id, m.name
		ORDER BY total_qty DESC, m.name ASC
	`, parseDateToISO(startDate), parseDateToISO(endDate))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DrugTotal, 0)
	for rows.Next() {
		var r DrugTotal
		if err := rows.Scan(&r.MedicineID, &r.MedicineName, &r.TotalQuantity); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DrugImportTotals(startDate, endDate string) ([]DrugTotal, error) {
	rows, err := s.db.Query(`
		SELECT m.id, m.name, SUM(d.quantity) AS total_qty
		FROM drug_imports d
		JOIN medicines m ON m.id = d.medicine_id
		WHERE d.import_date BETWEEN ? AND ?
		GROUP BY m.id, m.name
		ORDER BY total_qty DESC, m.name ASC
	`, parseDateToISO(startDate), parseDateToISO(endDate))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DrugTotal, 0)
	for rows.Next() {
		var r DrugTotal
		if err := rows.Scan(&r.MedicineID, &r.MedicineName, &r.TotalQuantity); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DrugRemainder(startDate, endDate string) ([]DrugBalance, error) {
	sDate := parseDateToISO(startDate)
	eDate := parseDateToISO(endDate)
	rows, err := s.db.Query(`
		WITH imp AS (
			SELECT medicine_id, SUM(quantity) AS total_in
			FROM drug_imports
			WHERE import_date BETWEEN ? AND ?
			GROUP BY medicine_id
		),
		exp AS (
			SELECT medicine_id, SUM(quantity) AS total_out
			FROM prescription_items
			WHERE visit_date BETWEEN ? AND ?
			GROUP BY medicine_id
		)
		SELECT
			m.id,
			m.name,
			COALESCE(imp.total_in, 0) AS total_in,
			COALESCE(exp.total_out, 0) AS total_out,
			COALESCE(imp.total_in, 0) - COALESCE(exp.total_out, 0) AS remainder
		FROM medicines m
		LEFT JOIN imp ON imp.medicine_id = m.id
		LEFT JOIN exp ON exp.medicine_id = m.id
		WHERE COALESCE(imp.total_in, 0) > 0 OR COALESCE(exp.total_out, 0) > 0
		ORDER BY m.name ASC
	`, sDate, eDate, sDate, eDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DrugBalance, 0)
	for rows.Next() {
		var r DrugBalance
		if err := rows.Scan(&r.MedicineID, &r.MedicineName, &r.TotalImport, &r.TotalExport, &r.Remainder); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Reads directly from pre-aggregated monthly_drug_stats rollup table (< 1ms!)
func (s *Store) DrugPeriodReport(mode, period string) ([]DrugBalance, error) {
	var rows *sql.Rows
	var err error
	if mode == "year" {
		startYM := period + "-01"
		endYM := period + "-12"
		rows, err = s.db.Query(`
			SELECT
				m.id,
				m.name,
				SUM(s.total_import) AS total_in,
				SUM(s.total_export) AS total_out,
				SUM(s.total_import - s.total_export) AS remainder
			FROM monthly_drug_stats s
			JOIN medicines m ON m.id = s.medicine_id
			WHERE s.year_month BETWEEN ? AND ?
			GROUP BY m.id, m.name
			HAVING total_in > 0 OR total_out > 0
			ORDER BY total_out DESC, m.name ASC
		`, startYM, endYM)
	} else {
		rows, err = s.db.Query(`
			SELECT
				m.id,
				m.name,
				s.total_import,
				s.total_export,
				s.total_import - s.total_export AS remainder
			FROM monthly_drug_stats s
			JOIN medicines m ON m.id = s.medicine_id
			WHERE s.year_month = ? AND (s.total_import > 0 OR s.total_export > 0)
			ORDER BY s.total_export DESC, m.name ASC
		`, period)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DrugBalance, 0)
	for rows.Next() {
		var r DrugBalance
		if err := rows.Scan(&r.MedicineID, &r.MedicineName, &r.TotalImport, &r.TotalExport, &r.Remainder); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) RebuildMonthlyStats() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.Exec("DELETE FROM monthly_drug_stats;"); err != nil {
		return err
	}
	if _, err = tx.Exec(`
		INSERT INTO monthly_drug_stats(year_month, medicine_id, total_import, total_export)
		SELECT year_month, medicine_id, SUM(quantity), 0
		FROM drug_imports
		GROUP BY year_month, medicine_id;
	`); err != nil {
		return err
	}
	if _, err = tx.Exec(`
		INSERT INTO monthly_drug_stats(year_month, medicine_id, total_import, total_export)
		SELECT year_month, medicine_id, 0, SUM(quantity)
		FROM prescription_items
		GROUP BY year_month, medicine_id
		ON CONFLICT(year_month, medicine_id)
		DO UPDATE SET total_export = excluded.total_export;
	`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ImportVisitsCSV(csvText string) (imported int, skipped int, err error) {
	csvText = strings.TrimPrefix(csvText, "\uFEFF")
	r := csv.NewReader(strings.NewReader(csvText))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	records, err := r.ReadAll()
	if err != nil {
		return 0, 0, err
	}
	if len(records) == 0 {
		return 0, 0, errors.New("file CSV trống")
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

	for i, row := range records {
		if len(row) < 3 {
			skipped++
			continue
		}
		// Skip header row
		if i == 0 && (strings.Contains(normalizeVi(row[0]), "ngay") || strings.Contains(normalizeVi(row[2]), "ho va ten")) {
			continue
		}
		getCol := func(idx int) string {
			if idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}
		fullName := getCol(2)
		phone := getCol(1)
		if fullName == "" && phone == "" {
			skipped++
			continue
		}
		yob, _ := strconv.Atoi(getCol(3))
		if yob <= 0 {
			yob = 2000
		}
		in := VisitInput{
			VisitDate: getCol(0),
			Phone:     phone,
			FullName:  fullName,
			BirthYear: yob,
			Address:   getCol(4),
			Symptoms:  getCol(5),
			DrugsText: getCol(6),
			Protocol:  getCol(7),
		}
		if _, err = s.createVisitTx(tx, in); err != nil {
			return 0, 0, err
		}
		imported++
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, err
	}
	_, _ = s.SyncAllJSON()
	return imported, skipped, nil
}

func (s *Store) BackupDatabase() (string, error) {
	backupDir := filepath.Join(filepath.Dir(s.dbPath), "backups")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("clinic_backup_%s.db", time.Now().Format("20060102_150405"))
	dest := filepath.Join(backupDir, name)
	escaped := strings.ReplaceAll(dest, "'", "''")
	if _, err := s.db.Exec(fmt.Sprintf("VACUUM INTO '%s';", escaped)); err != nil {
		return "", err
	}
	return dest, nil
}

func (s *Store) SystemInfo() (SystemInfo, error) {
	info := SystemInfo{
		Engine:             "Go + Pure-Go SQLite (Phương án A)",
		DBPath:             s.dbPath,
		JSONDir:            s.JSONBaseDir(),
		JSONFileCount:      s.CountJSONPartitionFiles(),
		HasEncryptedBundle: s.HasEncryptedBundle(),
	}
	_ = s.db.QueryRow("SELECT COUNT(*) FROM patients").Scan(&info.PatientCount)
	_ = s.db.QueryRow("SELECT COUNT(*) FROM visits").Scan(&info.VisitCount)
	_ = s.db.QueryRow("SELECT COUNT(*) FROM prescription_items").Scan(&info.PrescriptionCount)
	_ = s.db.QueryRow("SELECT COUNT(*) FROM locations").Scan(&info.LocationCount)
	return info, nil
}

var (
	symLeadPrefixRe  = regexp.MustCompile(`(?i)^\s*(t\.?k\.?|tái\s*khám|tkhám|khám)\s*[-:.,]*\s*`)
	symLeadMethodRe  = regexp.MustCompile(`(?i)^\s*(thay\s*băng|lấy\s*thuốc|sau\s*mổ|mổ|tiểu\s*phẫu|cắt\s*chỉ|rạch|hút\s*dịch|chọc\s*hút|lấy\s*kq(\s*(fna|gpb|hmmd))?|g[ởử]i\s*gpb|fna|siêu\s*âm|tư\s*vấn\s*mổ\s*bv)\s*[-:.,]*\s*`)
	symTrailMethodRe = regexp.MustCompile(`(?i)\s*\+?\s*(g[ởử]i\s*gpb|lấy\s*kq(\s*(fna|gpb|hmmd))?|lấy\s*thuốc|xét\s*nghiệm\s*fna|fna|hút\s*dịch)\s*$`)
	symInnerTkRe     = regexp.MustCompile(`(?i)\b(tk|t\.?k\.?|tkhám)\b`)
	symSplitRe       = regexp.MustCompile(`[+,;]+`)
)

var ignoredSymptomNorms = map[string]bool{
	"": true, "khong": true, "k": true, "tk": true, "kham": true, "tkham": true,
	"thay bang": true, "lay thuoc": true, "mo": true, "sau mo": true, "cat chi": true,
	"fna": true, "lay kq": true, "lay kq fna": true, "lay kq gpb": true,
	"lay kq hmmd": true, "goi gpb": true, "gui gpb": true, "hut dich": true,
	"sieu am": true, "va hmmd": true, "xem kq fna": true, "zalo": true,
	"tu van mo bv": true, "da mo": true, "bv": true,
}

func extractSymptomOrganPhrases(raw string) []string {
	s := cleanSpaces(raw)
	if s == "" || normalizeVi(s) == "khong" {
		return nil
	}
	s = symLeadPrefixRe.ReplaceAllString(s, "")
	s = symLeadMethodRe.ReplaceAllString(s, "")
	s = symTrailMethodRe.ReplaceAllString(s, "")
	s = symInnerTkRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "(", " ")
	s = strings.ReplaceAll(s, ")", " ")

	parts := symSplitRe.Split(s, -1)
	seen := make(map[string]bool)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		c := strings.Trim(cleanSpaces(p), "-:.,;+ ")
		c = symLeadMethodRe.ReplaceAllString(c, "")
		c = strings.Trim(cleanSpaces(c), "-:.,;+ ")
		norm := normalizeVi(c)
		if len([]rune(c)) < 2 || len([]rune(c)) > 36 || ignoredSymptomNorms[norm] {
			continue
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, c)
		}
	}
	return out
}

func inferOrganCategory(norm string) string {
	if strings.HasPrefix(norm, "k ") {
		return "k"
	}
	for _, kw := range []string{"giap", "buou co", "hach", "sau gay", "mang tai", "u co"} {
		if strings.Contains(norm, kw) {
			return "neck"
		}
	}
	return "organ"
}

// AutoLearnSymptomKeywords checks phrases in newly saved symptoms; if a brand-new
// organ/condition now appears in >= 2 visits and was never hidden by the user,
// it is automatically added to symptom_keywords.
func (s *Store) AutoLearnSymptomKeywords(symptoms string) {
	phrases := extractSymptomOrganPhrases(symptoms)
	if len(phrases) == 0 {
		return
	}
	candidates := make(map[string]string)
	for _, p := range phrases {
		norm := normalizeVi(p)
		var exists int
		_ = s.db.QueryRow("SELECT COUNT(*) FROM symptom_keywords WHERE kind = 'organ' AND label_norm = ?", norm).Scan(&exists)
		if exists == 0 {
			candidates[norm] = p
		}
	}
	if len(candidates) == 0 {
		return
	}

	rows, err := s.db.Query("SELECT symptoms FROM visits WHERE TRIM(COALESCE(symptoms, '')) != ''")
	if err != nil {
		return
	}
	defer rows.Close()

	counts := make(map[string]int, len(candidates))
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			continue
		}
		for _, ph := range extractSymptomOrganPhrases(sym) {
			n := normalizeVi(ph)
			if _, ok := candidates[n]; ok {
				counts[n]++
			}
		}
	}
	for norm, label := range candidates {
		if counts[norm] >= 2 {
			_, _ = s.db.Exec(`
				INSERT OR IGNORE INTO symptom_keywords(kind, label, label_norm, category, sort_order, is_auto, is_hidden)
				VALUES ('organ', ?, ?, ?, 200, 1, 0)
			`, label, norm, inferOrganCategory(norm))
		}
	}
}

func (s *Store) ListSymptomKeywords() ([]SymptomKeyword, error) {
	rows, err := s.db.Query(`
		SELECT id, kind, label, category, sort_order, is_auto
		FROM symptom_keywords
		WHERE is_hidden = 0
		ORDER BY kind ASC, sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SymptomKeyword, 0)
	for rows.Next() {
		var kw SymptomKeyword
		if err := rows.Scan(&kw.ID, &kw.Kind, &kw.Label, &kw.Category, &kw.SortOrder, &kw.IsAuto); err != nil {
			return nil, err
		}
		out = append(out, kw)
	}
	return out, rows.Err()
}

func (s *Store) SaveSymptomKeyword(id int64, kind, label, category string, sortOrder int) (int64, error) {
	kind = strings.TrimSpace(strings.ToLower(kind))
	if kind != "method" && kind != "organ" {
		kind = "organ"
	}
	label = cleanSpaces(label)
	if label == "" {
		return 0, fmt.Errorf("Tên từ khóa không được để trống")
	}
	norm := normalizeVi(label)
	category = strings.TrimSpace(strings.ToLower(category))
	if kind == "method" {
		category = "method"
	} else if category != "k" && category != "neck" && category != "organ" {
		category = inferOrganCategory(norm)
	}
	if sortOrder <= 0 {
		sortOrder = 100
	}

	if id > 0 {
		if _, err := s.db.Exec(`
			UPDATE symptom_keywords
			SET kind = ?, label = ?, label_norm = ?, category = ?, sort_order = ?, is_auto = 0, is_hidden = 0
			WHERE id = ?
		`, kind, label, norm, category, sortOrder, id); err != nil {
			return 0, err
		}
		return id, nil
	}

	var existingID int64
	err := s.db.QueryRow("SELECT id FROM symptom_keywords WHERE kind = ? AND label_norm = ?", kind, norm).Scan(&existingID)
	if err == nil && existingID > 0 {
		if _, err := s.db.Exec(`
			UPDATE symptom_keywords
			SET label = ?, category = ?, sort_order = ?, is_auto = 0, is_hidden = 0
			WHERE id = ?
		`, label, category, sortOrder, existingID); err != nil {
			return 0, err
		}
		return existingID, nil
	}

	res, err := s.db.Exec(`
		INSERT INTO symptom_keywords(kind, label, label_norm, category, sort_order, is_auto, is_hidden)
		VALUES (?, ?, ?, ?, ?, 0, 0)
	`, kind, label, norm, category, sortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteSymptomKeyword(id int64) error {
	// Mark is_hidden = 1 so auto-learn will never resurrect a user-deleted keyword
	_, err := s.db.Exec("UPDATE symptom_keywords SET is_hidden = 1 WHERE id = ?", id)
	return err
}

func (s *Store) MineSymptomKeywords(minCount, limit int) ([]MinedSymptomKeyword, error) {
	if minCount <= 0 {
		minCount = 2
	}
	if limit <= 0 {
		limit = 40
	}

	activeSet := make(map[string]bool)
	kRows, err := s.db.Query("SELECT label_norm FROM symptom_keywords WHERE kind = 'organ' AND is_hidden = 0")
	if err == nil {
		for kRows.Next() {
			var n string
			if err := kRows.Scan(&n); err == nil {
				activeSet[n] = true
			}
		}
		kRows.Close()
	}

	vRows, err := s.db.Query("SELECT symptoms FROM visits WHERE TRIM(COALESCE(symptoms, '')) != ''")
	if err != nil {
		return nil, err
	}
	defer vRows.Close()

	type stat struct {
		count    int
		variants map[string]int
	}
	stats := make(map[string]*stat)
	for vRows.Next() {
		var sym string
		if err := vRows.Scan(&sym); err != nil {
			continue
		}
		for _, ph := range extractSymptomOrganPhrases(sym) {
			n := normalizeVi(ph)
			st, ok := stats[n]
			if !ok {
				st = &stat{variants: make(map[string]int)}
				stats[n] = st
			}
			st.count++
			st.variants[ph]++
		}
	}

	out := make([]MinedSymptomKeyword, 0)
	for norm, st := range stats {
		if st.count < minCount {
			continue
		}
		bestLabel := norm
		bestCnt := -1
		for v, vc := range st.variants {
			if vc > bestCnt {
				bestCnt = vc
				bestLabel = v
			}
		}
		out = append(out, MinedSymptomKeyword{
			Label:      bestLabel,
			Category:   inferOrganCategory(norm),
			Count:      st.count,
			InKeywords: activeSet[norm],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].InKeywords != out[j].InKeywords {
			return !out[i].InKeywords // Show brand-new unadded keywords first!
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
