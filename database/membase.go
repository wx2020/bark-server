package database

import (
	"fmt"
	"strings"
	"time"
)

var (
	cacheKey           = "MemoryBaseKey"
	cacheDeviceRecords = map[string]*DeviceRecord{}
)

type MemBase struct {
}

func NewMemBase() Database {
	return &MemBase{}
}

func (d *MemBase) CountAll() (int, error) {
	return 1, nil
}

func (d *MemBase) DeviceTokenByKey(key string) (*DeviceRecord, error) {
	if cacheKey != key || len(cacheDeviceRecords) == 0 {
		return nil, fmt.Errorf("key not found")
	}
	// Prefer the iOS record, then any other type.
	if record, ok := cacheDeviceRecords[DeviceTypeIOS]; ok && record.Token != "" {
		copied := *record
		return &copied, nil
	}
	for _, record := range cacheDeviceRecords {
		if record.Token != "" {
			copied := *record
			return &copied, nil
		}
	}
	return nil, fmt.Errorf("key not found")
}

func (d *MemBase) DeviceTokensByKey(key string) (map[string]string, error) {
	if key != cacheKey {
		return nil, fmt.Errorf("key not found")
	}
	result := make(map[string]string)
	for deviceType, record := range cacheDeviceRecords {
		if record.Token != "" {
			result[deviceType] = record.Token
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("key not found")
	}
	return result, nil
}

func (d *MemBase) SaveDeviceTokenByKey(key, token, deviceType string) (string, error) {
	if key != "" && key != cacheKey {
		return "", fmt.Errorf("key not found")
	}
	if key == "" {
		key = cacheKey
	}
	deviceType = normalizeDeviceType(deviceType)
	// Deep copy prevents Fiber memory overwrite bugs.
	cacheDeviceRecords[deviceType] = &DeviceRecord{
		Token:     strings.Clone(token),
		Type:      deviceType,
		UpdatedAt: time.Now().Unix(),
	}
	return key, nil
}

func (d *MemBase) DeleteDeviceByKey(key string) error {
	if key != "" && key != cacheKey {
		return fmt.Errorf("key not found")
	}
	cacheDeviceRecords = map[string]*DeviceRecord{}
	return nil
}

func (d *MemBase) Close() error {
	return nil
}
