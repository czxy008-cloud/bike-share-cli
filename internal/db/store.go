package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"bike-share-cli/internal/models"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func NewStore() (*Store, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("获取用户目录失败: %w", err)
	}
	dataDir := filepath.Join(homeDir, ".bike-share-cli")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	dbPath := filepath.Join(dataDir, "bikeops.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	s := &Store{db: db}
	if err := s.initSchema(); err != nil {
		return nil, err
	}
	return s, nil
}

func NewStoreWithPath(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	s := &Store{db: db}
	if err := s.initSchema(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS fault_records (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		bike_id TEXT NOT NULL,
		fault_code TEXT NOT NULL,
		latitude REAL NOT NULL DEFAULT 0,
		longitude REAL NOT NULL DEFAULT 0,
		region TEXT NOT NULL DEFAULT '',
		fleet TEXT NOT NULL DEFAULT '',
		repair_action TEXT NOT NULL DEFAULT '',
		repair_time_min INTEGER NOT NULL DEFAULT 0,
		repaired INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		synced INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX IF NOT EXISTS idx_fault_region ON fault_records(region);
	CREATE INDEX IF NOT EXISTS idx_fault_fleet ON fault_records(fleet);
	CREATE INDEX IF NOT EXISTS idx_fault_created ON fault_records(created_at);
	CREATE INDEX IF NOT EXISTS idx_fault_synced ON fault_records(synced);
	`
	_, err := s.db.Exec(schema)
	if err != nil {
		return fmt.Errorf("初始化数据库表失败: %w", err)
	}
	return nil
}

func (s *Store) InsertFaultRecord(r *models.FaultRecord) error {
	now := time.Now()
	r.CreatedAt = now
	r.UpdatedAt = now
	r.Synced = false
	res, err := s.db.Exec(`
		INSERT INTO fault_records
		(bike_id, fault_code, latitude, longitude, region, fleet,
		 repair_action, repair_time_min, repaired, created_at, updated_at, synced)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, r.BikeID, string(r.FaultCode), r.Latitude, r.Longitude, r.Region, r.Fleet,
		r.RepairAction, r.RepairTime, boolToInt(r.Repaired),
		r.CreatedAt, r.UpdatedAt, boolToInt(r.Synced))
	if err != nil {
		return fmt.Errorf("插入故障记录失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	r.ID = id
	return nil
}

func (s *Store) ListFaultRecords(limit, offset int) ([]models.FaultRecord, error) {
	rows, err := s.db.Query(`
		SELECT id, bike_id, fault_code, latitude, longitude, region, fleet,
		       repair_action, repair_time_min, repaired, created_at, updated_at, synced
		FROM fault_records
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []models.FaultRecord
	for rows.Next() {
		var r models.FaultRecord
		var faultCode string
		var repaired, synced int
		err := rows.Scan(&r.ID, &r.BikeID, &faultCode, &r.Latitude, &r.Longitude,
			&r.Region, &r.Fleet, &r.RepairAction, &r.RepairTime, &repaired,
			&r.CreatedAt, &r.UpdatedAt, &synced)
		if err != nil {
			return nil, err
		}
		r.FaultCode = models.FaultCode(faultCode)
		r.Repaired = intToBool(repaired)
		r.Synced = intToBool(synced)
		records = append(records, r)
	}
	return records, nil
}

func (s *Store) GetUnsyncedRecords() ([]models.FaultRecord, error) {
	rows, err := s.db.Query(`
		SELECT id, bike_id, fault_code, latitude, longitude, region, fleet,
		       repair_action, repair_time_min, repaired, created_at, updated_at, synced
		FROM fault_records WHERE synced = 0
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []models.FaultRecord
	for rows.Next() {
		var r models.FaultRecord
		var faultCode string
		var repaired, synced int
		err := rows.Scan(&r.ID, &r.BikeID, &faultCode, &r.Latitude, &r.Longitude,
			&r.Region, &r.Fleet, &r.RepairAction, &r.RepairTime, &repaired,
			&r.CreatedAt, &r.UpdatedAt, &synced)
		if err != nil {
			return nil, err
		}
		r.FaultCode = models.FaultCode(faultCode)
		r.Repaired = intToBool(repaired)
		r.Synced = intToBool(synced)
		records = append(records, r)
	}
	return records, nil
}

func (s *Store) MarkSynced(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("UPDATE fault_records SET synced = 1, updated_at = ? WHERE id = ?")
	if err != nil {
		return err
	}
	defer stmt.Close()
	now := time.Now()
	for _, id := range ids {
		if _, err := stmt.Exec(now, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) QueryRecordsByRange(region, fleet string, start, end time.Time) ([]models.FaultRecord, error) {
	query := `
		SELECT id, bike_id, fault_code, latitude, longitude, region, fleet,
		       repair_action, repair_time_min, repaired, created_at, updated_at, synced
		FROM fault_records
		WHERE created_at >= ? AND created_at <= ?
	`
	args := []interface{}{start, end}
	if region != "" {
		query += " AND region = ?"
		args = append(args, region)
	}
	if fleet != "" {
		query += " AND fleet = ?"
		args = append(args, fleet)
	}
	query += " ORDER BY created_at DESC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []models.FaultRecord
	for rows.Next() {
		var r models.FaultRecord
		var faultCode string
		var repaired, synced int
		err := rows.Scan(&r.ID, &r.BikeID, &faultCode, &r.Latitude, &r.Longitude,
			&r.Region, &r.Fleet, &r.RepairAction, &r.RepairTime, &repaired,
			&r.CreatedAt, &r.UpdatedAt, &synced)
		if err != nil {
			return nil, err
		}
		r.FaultCode = models.FaultCode(faultCode)
		r.Repaired = intToBool(repaired)
		r.Synced = intToBool(synced)
		records = append(records, r)
	}
	return records, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func intToBool(i int) bool {
	return i != 0
}
