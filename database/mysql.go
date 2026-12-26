package database

import (
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/go-sql-driver/mysql"
	"github.com/lithammer/shortuuid/v3"
	"github.com/mritd/logger"
)

type MySQL struct {
}

var mysqlDB *sql.DB

const (
	dbSchemaCreate = "" +
		"CREATE TABLE IF NOT EXISTS `devices` (" +
		"    `id` INT UNSIGNED NOT NULL AUTO_INCREMENT," +
		"    `key` VARCHAR(255) NOT NULL," +
		"    `token` VARCHAR(512) NOT NULL," +
		"    `device_type` VARCHAR(20) NOT NULL DEFAULT 'ios'," +
		"    `updated_at` BIGINT NOT NULL DEFAULT 0," +
		"    PRIMARY KEY (`id`)," +
		"    UNIQUE KEY `key_device_type` (`key`, `device_type`)" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"
)

func NewMySQL(dsn string) Database {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		logger.Fatalf("failed to open database connection (%s): %v", dsn, err)
	}

	_, err = db.Exec(dbSchemaCreate)
	if err != nil {
		logger.Fatalf("failed to init database schema(%s): %v", dbSchemaCreate, err)
	}

	migrateMySQLDevice(db)

	mysqlDB = db
	return &MySQL{}
}

func mysqlColumnExists(db *sql.DB, column string) bool {
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'devices' AND COLUMN_NAME = ?",
		column,
	).Scan(&count)
	if err != nil {
		logger.Fatalf("failed to check database schema: %v", err)
	}
	return count > 0
}

func mysqlIndexExists(db *sql.DB, index string) bool {
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'devices' AND INDEX_NAME = ?",
		index,
	).Scan(&count)
	if err != nil {
		logger.Fatalf("failed to check database schema: %v", err)
	}
	return count > 0
}

func mysqlExecMigration(db *sql.DB, stmt string) {
	if _, err := db.Exec(stmt); err != nil {
		logger.Fatalf("failed to migrate database schema(%s): %v", stmt, err)
	}
}

// migrateMySQLDevice upgrades pre-device_type tables (either the original
// upstream schema with UNIQUE KEY on `key`, or this fork's earlier schema with
// a `platform` column) to the multi-device-type schema.
func migrateMySQLDevice(db *sql.DB) {
	// 1. device_type column (rename the fork's legacy `platform` column if present)
	if !mysqlColumnExists(db, "device_type") {
		if mysqlColumnExists(db, "platform") {
			mysqlExecMigration(db, "ALTER TABLE `devices` CHANGE COLUMN `platform` `device_type` VARCHAR(20) NOT NULL DEFAULT 'ios'")
		} else {
			mysqlExecMigration(db, "ALTER TABLE `devices` ADD COLUMN `device_type` VARCHAR(20) NOT NULL DEFAULT 'ios'")
		}
	}

	// 2. updated_at column
	if !mysqlColumnExists(db, "updated_at") {
		mysqlExecMigration(db, "ALTER TABLE `devices` ADD COLUMN `updated_at` BIGINT NOT NULL DEFAULT 0")
	}

	// 3. widen token column for FCM registration tokens when needed
	var tokenLength int
	if err := db.QueryRow(
		"SELECT COALESCE(CHARACTER_MAXIMUM_LENGTH, 0) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'devices' AND COLUMN_NAME = 'token'",
	).Scan(&tokenLength); err != nil {
		logger.Fatalf("failed to check database schema: %v", err)
	}
	if tokenLength > 0 && tokenLength < 512 {
		mysqlExecMigration(db, "ALTER TABLE `devices` MODIFY COLUMN `token` VARCHAR(512) NOT NULL")
	}

	// 4. uniqueness must be on (key, device_type) so one key can hold multiple devices
	if mysqlIndexExists(db, "key") {
		mysqlExecMigration(db, "ALTER TABLE `devices` DROP INDEX `key`")
	}
	if mysqlIndexExists(db, "key_platform") {
		mysqlExecMigration(db, "ALTER TABLE `devices` DROP INDEX `key_platform`")
	}
	if !mysqlIndexExists(db, "key_device_type") {
		mysqlExecMigration(db, "ALTER TABLE `devices` ADD UNIQUE INDEX `key_device_type` (`key`, `device_type`)")
	}
}

func NewMySQLWithTLS(dsn, tlsName, caPath, certPath, keyPath string, isSkipVerify bool) Database {
	// 1. Load and register TLS configuration
	logger.Infof("MySQL TLS CA: %v", caPath)
	logger.Infof("MySQL TLS client cert: %v", certPath)
	logger.Infof("MySQL TLS client key: %v", keyPath)
	logger.Infof("Server certificate verification skipped: %v", isSkipVerify)
	rootCertPool := x509.NewCertPool()
	pem, err := os.ReadFile(caPath)
	if err != nil {
		logger.Fatalf("failed to read CA cert: %v", err)
	}
	if ok := rootCertPool.AppendCertsFromPEM(pem); !ok {
		logger.Fatalf("failed to append CA cert")
	}

	var certs []tls.Certificate
	if certPath != "" && keyPath != "" {
		clientCert, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			logger.Fatalf("failed to load client cert and key: %v", err)
		}
		certs = []tls.Certificate{clientCert}
	}

	tlsConfig := &tls.Config{
		RootCAs:            rootCertPool,
		Certificates:       certs,
		InsecureSkipVerify: isSkipVerify,
	}

	if err := mysql.RegisterTLSConfig(tlsName, tlsConfig); err != nil {
		logger.Fatalf("failed to register TLS config: %v", err)
	}

	// 2. Append TLS parameter to DSN if missing
	if !strings.Contains(dsn, "tls=") {
		if strings.Contains(dsn, "?") {
			dsn = dsn + "&tls=" + tlsName
		} else {
			dsn = dsn + "?tls=" + tlsName
		}
	}

	// 3. Create and return the Database instance
	return NewMySQL(dsn)
}

func (d *MySQL) CountAll() (int, error) {
	var count int
	err := mysqlDB.QueryRow("SELECT COUNT(1) FROM `devices`").Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// DeviceTokenByKey returns one non-empty token for key, preferring iOS.
func (d *MySQL) DeviceTokenByKey(key string) (*DeviceRecord, error) {
	var token, deviceType string
	var updatedAt int64
	err := mysqlDB.QueryRow(
		"SELECT `token`, `device_type`, `updated_at` FROM `devices` WHERE `key`=? AND `token`<>'' ORDER BY CASE `device_type` WHEN 'ios' THEN 0 ELSE 1 END LIMIT 1",
		key,
	).Scan(&token, &deviceType, &updatedAt)
	if err != nil {
		return nil, err
	}

	return &DeviceRecord{Token: token, Type: normalizeDeviceType(deviceType), UpdatedAt: updatedAt}, nil
}

// DeviceTokensByKey returns all non-empty tokens for key: map[device_type]token.
func (d *MySQL) DeviceTokensByKey(key string) (map[string]string, error) {
	rows, err := mysqlDB.Query("SELECT `device_type`, `token` FROM `devices` WHERE `key`=? AND `token`<>''", key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var deviceType, token string
		if err := rows.Scan(&deviceType, &token); err != nil {
			return nil, err
		}
		result[normalizeDeviceType(deviceType)] = token
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("failed to get [%s] device token from database", key)
	}
	return result, nil
}

func (d *MySQL) SaveDeviceTokenByKey(key, token, deviceType string) (string, error) {
	if key == "" {
		// Generate a new UUID as the deviceKey when a new device register
		key = shortuuid.New()
	}

	deviceType = normalizeDeviceType(deviceType)
	now := time.Now().Unix()
	_, err := mysqlDB.Exec(
		"INSERT INTO `devices` (`key`,`token`,`device_type`,`updated_at`) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE `token`=?, `updated_at`=?",
		key, token, deviceType, now, token, now,
	)
	if err != nil {
		return "", err
	}

	return key, nil
}

func (d *MySQL) DeleteDeviceByKey(key string) error {
	_, err := mysqlDB.Exec("DELETE FROM `devices` WHERE `key`=?", key)
	return err
}

func (d *MySQL) Close() error {
	return mysqlDB.Close()
}
