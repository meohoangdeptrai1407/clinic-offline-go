package main

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	encMagic      = "CLNCENC1"
	encSaltLen    = 16
	encNonceLen   = 12
	encIterations = 100000
	encKeyLen     = 32
)

func (s *Store) EncryptedBundlePath() string {
	return filepath.Join(filepath.Dir(s.dbPath), "clinic_data.enc")
}

func (s *Store) HasEncryptedBundle() bool {
	st, err := os.Stat(s.EncryptedBundlePath())
	return err == nil && !st.IsDir() && st.Size() > int64(len(encMagic)+encSaltLen+encNonceLen+16)
}

func encryptBytesCLNCENC1(plaintext []byte, password string) ([]byte, error) {
	if len(strings.TrimSpace(password)) < 4 {
		return nil, errors.New("mật khẩu phải có ít nhất 4 ký tự")
	}

	// Gzip-compress SQLite database bytes first (~4x smaller)
	var gzBuf bytes.Buffer
	gzw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gzw.Write(plaintext); err != nil {
		_ = gzw.Close()
		return nil, err
	}
	if err := gzw.Close(); err != nil {
		return nil, err
	}

	salt := make([]byte, encSaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	nonce := make([]byte, encNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	key, err := pbkdf2.Key(sha256.New, password, salt, encIterations, encKeyLen)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nil, nonce, gzBuf.Bytes(), []byte(encMagic))

	out := make([]byte, 0, len(encMagic)+encSaltLen+encNonceLen+len(ciphertext))
	out = append(out, []byte(encMagic)...)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

func decryptBytesCLNCENC1(blob []byte, password string) ([]byte, error) {
	minLen := len(encMagic) + encSaltLen + encNonceLen + 16
	if len(blob) < minLen {
		return nil, errors.New("file mã hóa không hợp lệ hoặc bị hỏng")
	}
	if string(blob[:len(encMagic)]) != encMagic {
		return nil, errors.New("định dạng file mã hóa không đúng (không phải CLNCENC1)")
	}
	off := len(encMagic)
	salt := blob[off : off+encSaltLen]
	off += encSaltLen
	nonce := blob[off : off+encNonceLen]
	off += encNonceLen
	ciphertext := blob[off:]

	key, err := pbkdf2.Key(sha256.New, password, salt, encIterations, encKeyLen)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	gzData, err := gcm.Open(nil, nonce, ciphertext, []byte(encMagic))
	if err != nil {
		return nil, errors.New("sai mật khẩu giải mã hoặc file bị hỏng")
	}

	gzr, err := gzip.NewReader(bytes.NewReader(gzData))
	if err != nil {
		return nil, fmt.Errorf("lỗi giải nén dữ liệu: %w", err)
	}
	defer gzr.Close()

	plain, err := io.ReadAll(gzr)
	if err != nil {
		return nil, fmt.Errorf("lỗi đọc dữ liệu giải nén: %w", err)
	}
	if len(plain) < 16 || string(plain[:16]) != "SQLite format 3\x00" {
		return nil, errors.New("dữ liệu sau giải mã không phải SQLite hợp lệ")
	}
	return plain, nil
}

// ExportEncryptedBundle snapshots the live SQLite DB via VACUUM INTO, gzips & encrypts it with AES-256-GCM.
func (s *Store) ExportEncryptedBundle(password string, customOut string) (string, error) {
	outPath := customOut
	if outPath == "" {
		outPath = s.EncryptedBundlePath()
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return "", err
	}

	tmpSnap := outPath + ".snap.db"
	_ = os.Remove(tmpSnap)
	defer os.Remove(tmpSnap)

	escaped := strings.ReplaceAll(tmpSnap, "'", "''")
	if _, err := s.db.Exec(fmt.Sprintf("VACUUM INTO '%s';", escaped)); err != nil {
		return "", fmt.Errorf("tạo ảnh chụp DB thất bại: %w", err)
	}
	plainBytes, err := os.ReadFile(tmpSnap)
	if err != nil {
		return "", err
	}
	encBytes, err := encryptBytesCLNCENC1(plainBytes, password)
	if err != nil {
		return "", err
	}
	tmpEnc := outPath + ".tmp"
	if err := os.WriteFile(tmpEnc, encBytes, 0644); err != nil {
		return "", err
	}
	if err := os.Rename(tmpEnc, outPath); err != nil {
		return "", err
	}
	return outPath, nil
}

// UnlockEncryptedBundle decrypts data/clinic_data.enc (or customIn) and atomically replaces the live clinic.db.
func (s *Store) UnlockEncryptedBundle(password string, customIn string) (SystemInfo, error) {
	inPath := customIn
	if inPath == "" {
		inPath = s.EncryptedBundlePath()
	}
	blob, err := os.ReadFile(inPath)
	if err != nil {
		return SystemInfo{}, fmt.Errorf("không tìm thấy file mã hóa tại %s", inPath)
	}
	plainDB, err := decryptBytesCLNCENC1(blob, password)
	if err != nil {
		return SystemInfo{}, err
	}

	// Close current DB handle before replacing file on Windows
	_ = s.db.Close()
	_ = os.Remove(s.dbPath + "-wal")
	_ = os.Remove(s.dbPath + "-shm")

	tmpDB := s.dbPath + ".dec.tmp"
	if err := os.WriteFile(tmpDB, plainDB, 0644); err != nil {
		return SystemInfo{}, err
	}
	if err := os.Rename(tmpDB, s.dbPath); err != nil {
		return SystemInfo{}, err
	}

	newDB, err := sql.Open("sqlite", s.dbPath)
	if err != nil {
		return SystemInfo{}, err
	}
	newDB.SetMaxOpenConns(1)
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA cache_size = -16000;",
	}
	for _, p := range pragmas {
		if _, err := newDB.Exec(p); err != nil {
			_ = newDB.Close()
			return SystemInfo{}, err
		}
	}
	s.db = newDB
	_ = s.migrateAndSeed()
	_, _ = s.SyncAllJSON()
	return s.SystemInfo()
}
