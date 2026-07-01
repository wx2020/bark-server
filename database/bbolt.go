package database

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"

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

// DeviceTokenByKey get device token of specified key (backward compat: returns iOS token)
func (d *BboltDB) DeviceTokenByKey(key string) (string, error) {
	// Try new format: key|ios
	if token, err := d.getTokenByKey(key, PlatformIOS); err == nil {
		return token, nil
	}
	// Fallback to old format: key (backward compatible with pre-platform data)
	return d.getLegacyTokenByKey(key)
}

func (d *BboltDB) getLegacyTokenByKey(key string) (string, error) {
	var token string
	err := db.View(func(tx *bbolt.Tx) error {
		bs := tx.Bucket([]byte(bucketName)).Get([]byte(key))
		if bs == nil {
			return fmt.Errorf("failed to get [%s] device token from database", key)
		}
		token = string(bs)
		if len(token) == 0 {
			return fmt.Errorf("device token invalid")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func (d *BboltDB) getTokenByKey(key, platform string) (string, error) {
	bk := []byte(key + "|" + platform)
	var token string
	err := db.View(func(tx *bbolt.Tx) error {
		bs := tx.Bucket([]byte(bucketName)).Get(bk)
		if bs == nil {
			return fmt.Errorf("not found")
		}
		token = string(bs)
		if len(token) == 0 {
			return fmt.Errorf("device token invalid")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// DeviceTokensByKey returns all platform tokens for a key: map[platform]token
func (d *BboltDB) DeviceTokensByKey(key string) (map[string]string, error) {
	result := make(map[string]string)
	prefix := []byte(key + "|")

	err := db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))
		c := bucket.Cursor()
		for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
			platform := string(k[len(prefix):])
			result[platform] = string(v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Fallback: also check old format (no platform suffix) - treat as ios
	if _, hasIOS := result[PlatformIOS]; !hasIOS {
		if token, err := d.getLegacyTokenByKey(key); err == nil && token != "" {
			result[PlatformIOS] = token
		}
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("failed to get [%s] device token from database", key)
	}
	return result, nil
}

// SaveDeviceToken create or update device token of specified key and platform
func (d *BboltDB) SaveDeviceTokenByKey(key, deviceToken, platform string) (string, error) {
	err := db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(bucketName))

		// Check if any platform token exists for this key (new format)
		hasExisting := false
		prefix := []byte(key + "|")
		c := bucket.Cursor()
		for k, _ := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = c.Next() {
			hasExisting = true
			break
		}
		// Also check old format
		if !hasExisting {
			hasExisting = bucket.Get([]byte(key)) != nil
		}

		// If the deviceKey is empty or has no existing tokens, generate a new UUID
		if key == "" || !hasExisting {
			key = shortuuid.New()
		}

		// Migrate: delete old format key if it exists
		if bucket.Get([]byte(key)) != nil {
			_ = bucket.Delete([]byte(key))
		}

		// Store with platform suffix
		return bucket.Put([]byte(key+"|"+platform), []byte(deviceToken))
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

		// Delete old format
		_ = bucket.Delete([]byte(key))

		// Delete all platform-specific keys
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
