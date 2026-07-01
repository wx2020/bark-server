package database

import (
	"fmt"
	"strings"
)

var (
	cacheKey              = "MemoryBaseKey"
	cacheDeviceToken      = ""
	cachePlatformToken    = "" // FCM token stored separately
)

type MemBase struct {
}

func NewMemBase() Database {
	return &MemBase{}
}

func (d *MemBase) CountAll() (int, error) {
	return 1, nil
}

func (d *MemBase) DeviceTokenByKey(key string) (string, error) {
	if cacheKey == key && cacheDeviceToken != "" {
		return cacheDeviceToken, nil
	}
	return "nil", fmt.Errorf("key not found")
}

func (d *MemBase) DeviceTokensByKey(key string) (map[string]string, error) {
	if key != cacheKey || (cacheDeviceToken == "" && cachePlatformToken == "") {
		return nil, fmt.Errorf("key not found")
	}
	result := make(map[string]string)
	if cacheDeviceToken != "" {
		result[PlatformIOS] = cacheDeviceToken
	}
	if cachePlatformToken != "" {
		result[PlatformAndroid] = cachePlatformToken
	}
	return result, nil
}

func (d *MemBase) SaveDeviceTokenByKey(key, token, platform string) (string, error) {
	if key != "" && key != cacheKey {
		return "", fmt.Errorf("key not found")
	}
	switch platform {
	case PlatformIOS:
		cacheDeviceToken = strings.Clone(token)
	case PlatformAndroid:
		cachePlatformToken = strings.Clone(token)
	default:
		cacheDeviceToken = strings.Clone(token)
	}
	return cacheKey, nil
}

func (d *MemBase) DeleteDeviceByKey(key string) error {
	if key != "" && key != cacheKey {
		return fmt.Errorf("key not found")
	}
	cacheDeviceToken = ""
	cachePlatformToken = ""
	return nil
}

func (d *MemBase) Close() error {
	return nil
}
