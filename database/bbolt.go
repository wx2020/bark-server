package database

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/lithammer/shortuuid/v3"
	"github.com/mritd/logger"
	"go.etcd.io/bbolt"
)

// BboltDB implement Database interface with ETCD's bbolt
type BboltDB struct {
}

var dbOnce sync.Once
var db *bbolt.DB

const (
	bucketName = "device"
)

func NewBboltdb(dataDir string) Database {
	bboltSetup(dataDir)

	return &BboltDB{}
}

// CountAll Fetch records count
func (d *BboltDB) CountAll() (int, error) {
	var keypairCount int
	err := db.View(func(tx *bbolt.Tx) error {
		keypairCount = tx.Bucket([]byte(bucketName)).Stats().KeyN
		return nil
	})

	if err != nil {
		return 0, err
	}

	return keypairCount, nil
}

// Close close the db file
func (d *BboltDB) Close() error {
	return db.Close()
}

// DeviceTokenByKey get device token of specified key, preferring the iOS token.
func (d *BboltDB) DeviceTokenByKey(key string) (*DeviceRecord, error) {
	var record *DeviceRecord
	err := db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))

		// New format: key|<deviceType> -> JSON DeviceRecord (or legacy raw token)
		if bs := bucket.Get([]byte(key + "|" + DeviceTypeIOS)); bs != nil {
			r := parseStoredRecord(string(bs), DeviceTypeIOS)
			if r.Token != "" {
				record = r
				return nil
			}
		}

		// Legacy format: key -> JSON DeviceRecord (upstream) or raw token (old bark)
		if bs := bucket.Get([]byte(key)); bs != nil {
			r := parseDeviceRecord(string(bs))
			if r.Token != "" {
				record = r
				return nil
			}
		}

		// Any other device type (e.g. android)
		prefix := []byte(key + "|")
		c := bucket.Cursor()
		for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
			deviceType := string(k[len(prefix):])
			r := parseStoredRecord(string(v), deviceType)
			if r.Token != "" {
				record = r
				return nil
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, fmt.Errorf("failed to get [%s] device token from database", key)
	}
	return record, nil
}

// parseStoredRecord parses a per-type entry, using the key suffix as the authoritative device type.
func parseStoredRecord(raw, deviceType string) *DeviceRecord {
	record := parseDeviceRecord(raw)
	record.Type = normalizeDeviceType(deviceType)
	return record
}

// DeviceTokensByKey returns all device tokens for a key: map[deviceType]token
func (d *BboltDB) DeviceTokensByKey(key string) (map[string]string, error) {
	result := make(map[string]string)
	prefix := []byte(key + "|")

	err := db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))
		c := bucket.Cursor()
		for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
			deviceType := normalizeDeviceType(string(k[len(prefix):]))
			record := parseStoredRecord(string(v), deviceType)
			if record.Token != "" {
				result[deviceType] = record.Token
			}
		}

		// Legacy format: key -> JSON DeviceRecord or raw token
		if bs := bucket.Get([]byte(key)); bs != nil {
			record := parseDeviceRecord(string(bs))
			if record.Token != "" && result[record.Type] == "" {
				result[record.Type] = record.Token
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("failed to get [%s] device token from database", key)
	}
	return result, nil
}

// SaveDeviceTokenByKey create or update device token of specified key and device type
func (d *BboltDB) SaveDeviceTokenByKey(key, deviceToken, deviceType string) (string, error) {
	deviceType = normalizeDeviceType(deviceType)
	record := DeviceRecord{Token: deviceToken, Type: deviceType, UpdatedAt: time.Now().Unix()}
	data, err := json.Marshal(record)
	if err != nil {
		return "", err
	}

	err = db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))

		// Check if any token exists for this key (new or legacy format)
		hasExisting := false
		if key != "" {
			prefix := []byte(key + "|")
			c := bucket.Cursor()
			for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
				hasExisting = true
				break
			}
			if !hasExisting {
				hasExisting = bucket.Get([]byte(key)) != nil
			}
		}

		// If the deviceKey is empty or has no existing tokens, generate a new UUID
		if key == "" || !hasExisting {
			key = shortuuid.New()
		} else {
			// Migrate legacy key -> preserve its record under its own type before deleting it.
			if bs := bucket.Get([]byte(key)); bs != nil {
				legacy := parseDeviceRecord(string(bs))
				if legacy.Token != "" && legacy.Type != deviceType {
					legacyData, err := json.Marshal(legacy)
					if err != nil {
						return err
					}
					if err := bucket.Put([]byte(key+"|"+legacy.Type), legacyData); err != nil {
						return err
					}
				}
				_ = bucket.Delete([]byte(key))
			}
		}

		// Store with device type suffix
		return bucket.Put([]byte(key+"|"+deviceType), data)
	})

	if err != nil {
		return "", err
	}

	return key, nil
}

// DeleteDeviceByKey delete all tokens of specified key
func (d *BboltDB) DeleteDeviceByKey(key string) error {
	return db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))

		// Delete legacy format
		_ = bucket.Delete([]byte(key))

		// Delete all device-type specific keys
		prefix := []byte(key + "|")
		var delKeys [][]byte
		c := bucket.Cursor()
		for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
			delKeys = append(delKeys, k)
		}
		for _, k := range delKeys {
			_ = bucket.Delete(k)
		}
		return nil
	})
}

// bboltSetup setup the bbolt database
func bboltSetup(dataDir string) {
	dbOnce.Do(func() {
		logger.Infof("init database [%s]...", dataDir)
		if _, err := os.Stat(dataDir); os.IsNotExist(err) {
			if err = os.MkdirAll(dataDir, 0755); err != nil {
				logger.Fatalf("failed to create database storage dir(%s): %v", dataDir, err)
			}
		} else if err != nil {
			logger.Fatalf("failed to open database storage dir(%s): %v", dataDir, err)
		}

		bboltDB, err := bbolt.Open(filepath.Join(dataDir, "bark.db"), 0600, nil)
		if err != nil {
			logger.Fatalf("failed to create database file(%s): %v", filepath.Join(dataDir, "bark.db"), err)
		}
		err = bboltDB.Update(func(tx *bbolt.Tx) error {
			_, err := tx.CreateBucketIfNotExists([]byte(bucketName))
			return err
		})
		if err != nil {
			logger.Fatalf("failed to create database bucket: %v", err)
		}
		db = bboltDB
	})
}
