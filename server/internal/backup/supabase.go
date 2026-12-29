package backup

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const bucketName = "rpl-backups"
const objectName = "rpl_2026_27.db"

// Manager handles automatic background backups of the SQLite DB to Supabase Storage
// and automatic restore on cold boot when running on ephemeral filesystems (e.g., Render Free).
type Manager struct {
	supabaseURL string
	serviceKey  string
	dbPath      string
	client      *http.Client

	mu             sync.Mutex
	opMu           sync.Mutex // serializes WAL checkpoint + DB read/upload
	dirty          bool
	skipAutoBackup bool // set true when cold-boot restore fails transiently to avoid overwriting remote backup
	notifyCh       chan struct{}
	writerDB       *sql.DB
	bucketOK       bool
}

func NewManager(supabaseURL, serviceKey, dbPath string) *Manager {
	return &Manager{
		supabaseURL: strings.TrimRight(strings.TrimSpace(supabaseURL), "/"),
		serviceKey:  strings.TrimSpace(serviceKey),
		dbPath:      dbPath,
		client:      &http.Client{Timeout: 30 * time.Second},
		notifyCh:    make(chan struct{}, 1),
	}
}

func (m *Manager) Enabled() bool {
	return m.supabaseURL != "" && m.serviceKey != ""
}

// RestoreIfExists downloads the latest SQLite backup from Supabase before opening the DB.
func (m *Manager) RestoreIfExists(ctx context.Context) error {
	if !m.Enabled() {
		return nil
	}
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", m.supabaseURL, bucketName, objectName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.serviceKey)
	req.Header.Set("apikey", m.serviceKey)

	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		log.Println("Supabase backup: no existing backup found yet (will create on first write)")
		return nil
	}
	if resp.StatusCode == http.StatusBadRequest {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		bodyLower := strings.ToLower(string(b))
		if strings.Contains(bodyLower, "not_found") || strings.Contains(bodyLower, "object not found") || strings.Contains(bodyLower, "nosuchkey") {
			log.Println("Supabase backup: no existing backup found yet (will create on first write)")
			return nil
		}
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return fmt.Errorf("supabase restore status %d: %s", resp.StatusCode, string(b))
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return fmt.Errorf("supabase restore status %d: %s", resp.StatusCode, string(b))
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return err
	}
	if len(data) < 4096 {
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return fmt.Errorf("supabase backup file too small (%d bytes), skipping restore", len(data))
	}

	if err := os.MkdirAll(filepath.Dir(m.dbPath), 0o755); err != nil {
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return err
	}
	tmpPath := m.dbPath + ".restore.tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return err
	}
	// Remove stale WAL/SHM if any before replacing DB file
	_ = os.Remove(m.dbPath + "-wal")
	_ = os.Remove(m.dbPath + "-shm")
	if err := os.Rename(tmpPath, m.dbPath); err != nil {
		m.mu.Lock()
		m.skipAutoBackup = true
		m.mu.Unlock()
		return err
	}
	m.mu.Lock()
	m.skipAutoBackup = false
	m.mu.Unlock()
	log.Printf("Supabase backup: restored %d bytes to %s", len(data), m.dbPath)
	return nil
}

// Start launches the debounced background backup worker.
func (m *Manager) Start(ctx context.Context, writerDB *sql.DB) {
	if !m.Enabled() {
		return
	}
	m.writerDB = writerDB
	go func() {
		m.mu.Lock()
		skip := m.skipAutoBackup
		m.mu.Unlock()
		if skip {
			log.Println("Supabase backup: skipping auto-backup because cold-boot restore failed; run manual backup from /admin once verified")
		} else {
			if err := m.BackupNow(ctx); err != nil {
				log.Printf("Supabase initial backup error: %v", err)
			}
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-m.notifyCh:
				// Debounce 5 seconds so rapid ball taps batch into 1 upload
				select {
				case <-time.After(5 * time.Second):
				case <-ctx.Done():
					return
				}
				if m.isAutoBackupSkipped() {
					continue
				}
				if err := m.BackupNow(context.Background()); err != nil {
					log.Printf("Supabase backup error: %v", err)
				}
			}
		}
	}()
}

// AutoBackupIfAllowed runs a safe final backup on shutdown unless cold-boot restore failed.
func (m *Manager) AutoBackupIfAllowed(ctx context.Context) error {
	if !m.Enabled() || m.isAutoBackupSkipped() {
		return nil
	}
	return m.BackupNow(ctx)
}

func (m *Manager) isAutoBackupSkipped() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.skipAutoBackup
}

// NotifyWrite marks the database dirty and schedules an async backup.
func (m *Manager) NotifyWrite() {
	if !m.Enabled() {
		return
	}
	m.mu.Lock()
	m.dirty = true
	m.mu.Unlock()
	select {
	case m.notifyCh <- struct{}{}:
	default:
	}
}

// BackupNow checkpoints SQLite WAL and uploads rpl_2026_27.db to Supabase Storage.
func (m *Manager) BackupNow(ctx context.Context) error {
	if !m.Enabled() {
		return nil
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if err := m.ensureBucket(ctx); err != nil {
		return err
	}

	m.mu.Lock()
	m.dirty = false
	m.mu.Unlock()

	if m.writerDB != nil {
		if _, err := m.writerDB.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE);"); err != nil {
			log.Printf("Supabase backup: wal_checkpoint warning: %v", err)
		}
	}

	data, err := os.ReadFile(m.dbPath)
	if err != nil {
		return err
	}
	if len(data) < 4096 {
		return fmt.Errorf("local DB too small (%d bytes), refusing to overwrite backup", len(data))
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", m.supabaseURL, bucketName, objectName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.serviceKey)
	req.Header.Set("apikey", m.serviceKey)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("x-upsert", "true")

	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("supabase upload status %d: %s", resp.StatusCode, string(b))
	}
	// Successful explicit/manual backup re-enables automatic backups.
	m.mu.Lock()
	m.skipAutoBackup = false
	m.mu.Unlock()
	return nil
}

func (m *Manager) ensureBucket(ctx context.Context) error {
	m.mu.Lock()
	ok := m.bucketOK
	m.mu.Unlock()
	if ok {
		return nil
	}

	endpoint := fmt.Sprintf("%s/storage/v1/bucket", m.supabaseURL)
	payload := fmt.Sprintf(`{"id":%q,"name":%q,"public":false}`, bucketName, bucketName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.serviceKey)
	req.Header.Set("apikey", m.serviceKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusConflict {
		m.mu.Lock()
		m.bucketOK = true
		m.mu.Unlock()
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode == http.StatusBadRequest {
		lower := strings.ToLower(string(b))
		if strings.Contains(lower, "already exists") || strings.Contains(lower, "duplicate") {
			m.mu.Lock()
			m.bucketOK = true
			m.mu.Unlock()
			return nil
		}
	}
	return fmt.Errorf("create bucket status %d: %s", resp.StatusCode, string(b))
}
