package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

//go:embed web/*
var embeddedWeb embed.FS

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func openBrowserWindow(url string) {
	if runtime.GOOS == "windows" {
		// Prefer Edge/Chrome in clean --app mode (looks like a native desktop window!)
		candidates := []string{
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		}
		for _, bin := range candidates {
			if _, err := os.Stat(bin); err == nil {
				cmd := exec.Command(bin, "--app="+url)
				if startErr := cmd.Start(); startErr == nil {
					return
				}
			}
		}
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		return
	}
	_ = exec.Command("xdg-open", url).Start()
}

func runSmokeTest(dbPath string) error {
	store, err := OpenStore(dbPath)
	if err != nil {
		return err
	}
	defer store.Close()

	locs, err := store.ListLocations()
	if err != nil || len(locs) != 104 {
		return fmt.Errorf("expected 104 locations, got %d (err=%v)", len(locs), err)
	}
	meds, err := store.ListMedicines()
	if err != nil || len(meds) != 43 {
		return fmt.Errorf("expected 43 medicines, got %d (err=%v)", len(meds), err)
	}

	visitID, err := store.CreateVisit(VisitInput{
		VisitDate: "2026-04-15",
		Phone:     "0901234567",
		FullName:  "Nguyễn Văn Kiểm Thử",
		BirthYear: 1990,
		Address:   "phường Trảng Dài",
		Symptoms:  "Ho nhẹ",
		DrugsText: "Cefalexin (viên) x 15 Meloxicam (viên) x 10\nNolvadex 20 mg  (viên) x 10",
		Protocol:  "Uống 5 ngày",
	})
	if err != nil {
		return fmt.Errorf("create visit: %w", err)
	}
	// Verify auto-scaling into a new month folder/file (2026-05.json)
	visitMayID, err := store.CreateVisit(VisitInput{
		VisitDate: "2026-05-02",
		Phone:     "0901234567",
		FullName:  "Nguyễn Văn Kiểm Thử",
		BirthYear: 1990,
		Address:   "phường Trảng Dài",
		Symptoms:  "Tái khám tháng 5",
		DrugsText: "Panadol (viên) x 10",
		Protocol:  "Không",
	})
	if err != nil {
		return fmt.Errorf("create may visit: %w", err)
	}
	if _, err := os.Stat(filepath.Join(store.JSONBaseDir(), "2026", "2026-04.json")); err != nil {
		return fmt.Errorf("missing 2026-04.json: %w", err)
	}
	if _, err := os.Stat(filepath.Join(store.JSONBaseDir(), "2026", "2026-05.json")); err != nil {
		return fmt.Errorf("missing 2026-05.json: %w", err)
	}

	inserted, err := store.ImportDrugsBatch("2026-04-01", "Cefalexin (viên) x 100\nNolvadex 20 mg (viên) x 50")
	if err != nil || inserted != 2 {
		return fmt.Errorf("import drugs: inserted=%d err=%v", inserted, err)
	}

	monthReport, err := store.DrugPeriodReport("month", "2026-04")
	if err != nil || len(monthReport) != 3 {
		return fmt.Errorf("month report: expected 3 meds (same-line + multiline), got %d (err=%v)", len(monthReport), err)
	}
	yearReport, err := store.DrugPeriodReport("year", "2026")
	if err != nil || len(yearReport) != 4 {
		return fmt.Errorf("year report: expected 4 meds, got %d (err=%v)", len(yearReport), err)
	}
	rem, err := store.DrugRemainder("2026-04-01", "2026-04-30")
	if err != nil || len(rem) != 3 {
		return fmt.Errorf("remainder: len=%d err=%v", len(rem), err)
	}
	for _, r := range rem {
		if r.MedicineName == "Cefalexin (viên)" && r.Remainder != 85 {
			return fmt.Errorf("expected Cefalexin remainder 85, got %d", r.Remainder)
		}
		if r.MedicineName == "Nolvadex 20 mg (viên)" && r.Remainder != 40 {
			return fmt.Errorf("expected Nolvadex remainder 40, got %d", r.Remainder)
		}
	}

	page, err := store.ListVisits("kiem thu", "", "", 1, 50)
	if err != nil || page.Total != 2 {
		return fmt.Errorf("search Vietnamese without accents failed: total=%d err=%v", page.Total, err)
	}

	// Verify fresh DB auto-bootstrap from partitioned monthly JSONs!
	storePath := store.dbPath
	_ = store.Close()
	_ = os.Remove(storePath)
	_ = os.Remove(storePath + "-wal")
	_ = os.Remove(storePath + "-shm")

	store2, err := OpenStore(storePath)
	if err != nil {
		return fmt.Errorf("reopen bootstrap from JSON failed: %w", err)
	}
	defer store2.Close()
	info2, _ := store2.SystemInfo()
	if info2.VisitCount != 2 {
		return fmt.Errorf("expected 2 visits auto-bootstrapped from monthly JSONs, got %d", info2.VisitCount)
	}

	_ = store2.DeleteVisit(visitID)
	_ = store2.DeleteVisit(visitMayID)
	backupPath, err := store2.BackupDatabase()
	if err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}

	fmt.Printf("SMOKE_TEST_OK locations=%d medicines=%d json_files=%d backup=%s\n", len(locs), len(meds), store2.CountJSONPartitionFiles(), backupPath)
	return nil
}

func main() {
	lanMode := flag.Bool("lan", false, "Listen on 0.0.0.0 so other clinic PCs on LAN can connect")
	port := flag.Int("port", 18420, "Preferred HTTP port")
	noBrowser := flag.Bool("no-browser", false, "Do not auto-open browser window")
	dbPathFlag := flag.String("db", "", "Optional custom SQLite database path")
	smokeTest := flag.Bool("smoke-test", false, "Run automated verification on a fresh DB and exit")
	importJSONFlag := flag.String("import-json", "", "Import flat JSON visits file into SQLite + monthly JSON partitions and exit")
	importDrugImportsJSONFlag := flag.String("import-drug-imports-json", "", "Optional drug imports JSON file to import alongside --import-json")
	importCSVFlag := flag.String("import-csv", "", "Import 8-column CSV visits file into SQLite + monthly JSON partitions and exit")
	encryptOutFlag := flag.String("encrypt-out", "", "Encrypt SQLite DB into AES-256-GCM CLNCENC1 bundle and exit")
	testDecryptFlag := flag.String("test-decrypt", "", "Decrypt an AES-256-GCM CLNCENC1 bundle into --db and verify")
	passwordFlag := flag.String("password", "", "Passphrase for --encrypt-out or --test-decrypt")
	flag.Parse()

	if *smokeTest {
		if err := runSmokeTest(*dbPathFlag); err != nil {
			log.Fatalf("SMOKE TEST FAILED: %v", err)
		}
		return
	}

	if *importCSVFlag != "" {
		store, err := OpenStore(*dbPathFlag)
		if err != nil {
			log.Fatalf("OpenStore failed: %v", err)
		}
		defer store.Close()
		rawCSV, err := os.ReadFile(*importCSVFlag)
		if err != nil {
			log.Fatalf("Read CSV failed: %v", err)
		}
		imp, skip, err := store.ImportVisitsCSV(string(rawCSV))
		if err != nil {
			log.Fatalf("ImportVisitsCSV failed: %v", err)
		}
		_, _ = store.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
		_, _ = store.db.Exec("VACUUM;")
		_, _ = store.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
		info, _ := store.SystemInfo()
		fmt.Printf("CSV_IMPORT_OK imported=%d skipped=%d total_visits=%d total_patients=%d total_prescriptions=%d json_files=%d db=%s\n",
			imp, skip, info.VisitCount, info.PatientCount, info.PrescriptionCount, info.JSONFileCount, info.DBPath)
		return
	}

	if *encryptOutFlag != "" {
		store, err := OpenStore(*dbPathFlag)
		if err != nil {
			log.Fatalf("OpenStore failed: %v", err)
		}
		defer store.Close()
		out, err := store.ExportEncryptedBundle(*passwordFlag, *encryptOutFlag)
		if err != nil {
			log.Fatalf("ExportEncryptedBundle failed: %v", err)
		}
		st, _ := os.Stat(out)
		fmt.Printf("ENCRYPT_OK path=%s size_bytes=%d\n", out, st.Size())
		return
	}

	if *testDecryptFlag != "" {
		store, err := OpenStore(*dbPathFlag)
		if err != nil {
			log.Fatalf("OpenStore failed: %v", err)
		}
		defer store.Close()
		info, err := store.UnlockEncryptedBundle(*passwordFlag, *testDecryptFlag)
		if err != nil {
			log.Fatalf("UnlockEncryptedBundle failed: %v", err)
		}
		fmt.Printf("DECRYPT_OK visits=%d patients=%d prescriptions=%d json_files=%d\n",
			info.VisitCount, info.PatientCount, info.PrescriptionCount, info.JSONFileCount)
		return
	}

	if *importJSONFlag != "" {
		store, err := OpenStore(*dbPathFlag)
		if err != nil {
			log.Fatalf("OpenStore failed: %v", err)
		}
		defer store.Close()
		imp, skip, err := store.ImportVisitsFromJSONFile(*importJSONFlag)
		if err != nil {
			log.Fatalf("ImportVisitsFromJSONFile failed: %v", err)
		}
		impDrugs := 0
		if *importDrugImportsJSONFlag != "" {
			if _, statErr := os.Stat(*importDrugImportsJSONFlag); statErr == nil {
				impDrugs, err = store.ImportDrugImportsFromJSONFile(*importDrugImportsJSONFlag)
				if err != nil {
					log.Fatalf("ImportDrugImportsFromJSONFile failed: %v", err)
				}
			}
		}
		info, _ := store.SystemInfo()
		fmt.Printf("IMPORT_OK visits_imported=%d skipped=%d drug_imports=%d total_visits=%d total_patients=%d total_prescriptions=%d json_files=%d db=%s\n",
			imp, skip, impDrugs, info.VisitCount, info.PatientCount, info.PrescriptionCount, info.JSONFileCount, info.DBPath)
		return
	}

	store, err := OpenStore(*dbPathFlag)
	if err != nil {
		log.Fatalf("Không thể mở SQLite DB: %v", err)
	}
	defer store.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("/api/list_locations", func(w http.ResponseWriter, r *http.Request) {
		res, err := store.ListLocations()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/list_medicines", func(w http.ResponseWriter, r *http.Request) {
		res, err := store.ListMedicines()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/add_medicine", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		id, err := store.AddMedicine(req.Name)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]any{"id": id})
	})

	mux.HandleFunc("/api/rename_medicine", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := store.RenameMedicine(req.ID, req.Name); err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/list_drug_combos", func(w http.ResponseWriter, r *http.Request) {
		res, err := store.ListDrugCombos()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/save_drug_combo", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID        int64       `json:"id"`
			Name      string      `json:"name"`
			Items     []ComboItem `json:"items"`
			SortOrder int         `json:"sort_order"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		id, err := store.SaveDrugCombo(req.ID, req.Name, req.Items, req.SortOrder)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]any{"id": id})
	})

	mux.HandleFunc("/api/delete_drug_combo", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID int64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := store.DeleteDrugCombo(req.ID); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/mine_top_combos", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Limit int `json:"limit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.MineTopCombos(req.Limit)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/list_symptom_keywords", func(w http.ResponseWriter, r *http.Request) {
		res, err := store.ListSymptomKeywords()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/save_symptom_keyword", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID        int64  `json:"id"`
			Kind      string `json:"kind"`
			Label     string `json:"label"`
			Category  string `json:"category"`
			SortOrder int    `json:"sort_order"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		id, err := store.SaveSymptomKeyword(req.ID, req.Kind, req.Label, req.Category, req.SortOrder)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]any{"id": id})
	})

	mux.HandleFunc("/api/delete_symptom_keyword", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID int64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := store.DeleteSymptomKeyword(req.ID); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/mine_symptom_keywords", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MinCount int `json:"min_count"`
			Limit    int `json:"limit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.MineSymptomKeywords(req.MinCount, req.Limit)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/search_patients", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.SearchPatients(req.Query)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/create_visit", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input VisitInput `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		id, err := store.CreateVisit(req.Input)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]any{"id": id})
	})

	mux.HandleFunc("/api/update_visit", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID    int64      `json:"id"`
			Input VisitInput `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := store.UpdateVisit(req.ID, req.Input); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/delete_visit", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID int64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := store.DeleteVisit(req.ID); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/list_visits", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query    string `json:"query"`
			FromDate string `json:"from_date"`
			ToDate   string `json:"to_date"`
			Page     int    `json:"page"`
			PageSize int    `json:"page_size"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.ListVisits(req.Query, req.FromDate, req.ToDate, req.Page, req.PageSize)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/import_drugs_batch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ImportDate string `json:"import_date"`
			RawText    string `json:"raw_text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		count, err := store.ImportDrugsBatch(req.ImportDate, req.RawText)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]int{"inserted": count})
	})

	mux.HandleFunc("/api/list_recent_imports", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Limit int `json:"limit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.ListRecentImports(req.Limit)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/delete_drug_import", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID int64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := store.DeleteDrugImport(req.ID); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/drug_export_totals", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.DrugExportTotals(req.StartDate, req.EndDate)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/drug_import_totals", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.DrugImportTotals(req.StartDate, req.EndDate)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/drug_remainder", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.DrugRemainder(req.StartDate, req.EndDate)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/drug_period_report", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Mode   string `json:"mode"`
			Period string `json:"period"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := store.DrugPeriodReport(req.Mode, req.Period)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/rebuild_monthly_stats", func(w http.ResponseWriter, r *http.Request) {
		if err := store.RebuildMonthlyStats(); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/import_visits_csv", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CSVText string `json:"csv_text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		imported, skipped, err := store.ImportVisitsCSV(req.CSVText)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]int{"imported": imported, "skipped": skipped})
	})

	mux.HandleFunc("/api/backup_database", func(w http.ResponseWriter, r *http.Request) {
		path, err := store.BackupDatabase()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]string{"backup_path": path})
	})

	mux.HandleFunc("/api/sync_all_json", func(w http.ResponseWriter, r *http.Request) {
		count, err := store.SyncAllJSON()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]int{"files_written": count})
	})

	mux.HandleFunc("/api/export_encrypted_bundle", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		path, err := store.ExportEncryptedBundle(req.Password, "")
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]string{"enc_path": path})
	})

	mux.HandleFunc("/api/unlock_encrypted_bundle", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		info, err := store.UnlockEncryptedBundle(req.Password, "")
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("/api/system_info", func(w http.ResponseWriter, r *http.Request) {
		info, err := store.SystemInfo()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, info)
	})

	webFS, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(webFS)))

	host := "127.0.0.1"
	if *lanMode {
		host = "0.0.0.0"
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, *port))
	if err != nil {
		ln, err = net.Listen("tcp", fmt.Sprintf("%s:0", host))
		if err != nil {
			log.Fatalf("Không thể mở cổng mạng cục bộ: %v", err)
		}
	}

	actualPort := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	log.Printf("===================================================")
	log.Printf(" Quan Ly Benh Nhan & Thuoc (OFFLINE - Go + SQLite)")
	log.Printf(" Database : %s", store.dbPath)
	log.Printf(" Dia chi  : %s", url)
	log.Printf(" (Giu cua so nay mo trong khi su dung phan mem)")
	log.Printf("===================================================")

	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowserWindow(url)
		}()
	}

	if err := http.Serve(ln, mux); err != nil {
		log.Fatal(err)
	}
}
