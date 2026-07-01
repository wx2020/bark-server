package database

import (
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"fmt"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
	_ "github.com/go-sql-driver/mysql"
	"github.com/lithammer/shortuuid/v3"
	"github.com/mritd/logger"
)

type MySQL struct {
}

var mysqlDB *sql.DB

const (
	// Initial table creation (no platform column initially)
	dbSchemaCreate = "" +
		"CREATE TABLE IF NOT EXISTS `devices` (" +
		"    `id` INT UNSIGNED NOT NULL AUTO_INCREMENT," +
		"    `key` VARCHAR(255) NOT NULL," +
		"    `token` VARCHAR(512) NOT NULL," +
		"    PRIMARY KEY (`id`)," +
		"    UNIQUE KEY `key` (`key`)" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"

	// Migration: add platform column and adjust index
	dbSchemaMigrate1 = "" +
		"ALTER TABLE `devices` " +
		"ADD COLUMN `platform` VARCHAR(16) NOT NULL DEFAULT 'ios'"

	dbSchemaMigrate2 = "" +
		"ALTER TABLE `devices` " +
		"DROP INDEX `key`"

	dbSchemaMigrate3 = "" +
		"ALTER TABLE `devices` " +
		"ADD UNIQUE INDEX `key_platform` (`key`, `platform`)"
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

	// Run migrations (ignore errors if already applied)
	_, _ = db.Exec(dbSchemaMigrate1)
	_, _ = db.Exec(dbSchemaMigrate2)
	_, _ = db.Exec(dbSchemaMigrate3)

	mysqlDB = db
	return &MySQL{}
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

func (d *MySQL) DeviceTokenByKey(key string) (string, error) {
	// Backward compat: return iOS token
	var token string
	err := mysqlDB.QueryRow("SELECT `token` FROM `devices` WHERE `key`=? AND `platform`='ios'", key).Scan(&token)
	if err != nil {
		return "", err
	}

	return token, nil
}

func (d *MySQL) DeviceTokensByKey(key string) (map[string]string, error) {
	rows, err := mysqlDB.Query("SELECT `platform`, `token` FROM `devices` WHERE `key`=?", key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var platform, token string
		if err := rows.Scan(&platform, &token); err != nil {
			return nil, err
		}
		result[platform] = token
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("failed to get [%s] device token from database", key)
	}
	return result, nil
}

func (d *MySQL) SaveDeviceTokenByKey(key, token, platform string) (string, error) {
	if key == "" {
		key = shortuuid.New()
	}

	_, err := mysqlDB.Exec(
		"INSERT INTO `devices` (`key`,`token`,`platform`) VALUES (?,?,?) ON DUPLICATE KEY UPDATE `token`=?",
		key, token, platform, token,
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
