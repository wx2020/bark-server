package database

import (
	"fmt"
	"os"
)

type EnvBase struct {
}

func NewEnvBase() Database {
	return &EnvBase{}
}

func (d *EnvBase) CountAll() (int, error) {
	return 1, nil
}

func (d *EnvBase) DeviceTokenByKey(key string) (*DeviceRecord, error) {
	if key == os.Getenv("BARK_KEY") {
		return &DeviceRecord{
			Token: os.Getenv("BARK_DEVICE_TOKEN"),
			Type:  DeviceTypeIOS,
		}, nil
	}
	return nil, fmt.Errorf("key not found")
}

func (d *EnvBase) DeviceTokensByKey(key string) (map[string]string, error) {
	if key != os.Getenv("BARK_KEY") {
		return nil, fmt.Errorf("key not found")
	}

	result := make(map[string]string)
	if token := os.Getenv("BARK_DEVICE_TOKEN"); token != "" {
		result[DeviceTypeIOS] = token
	}
	if token := os.Getenv("BARK_ANDROID_TOKEN"); token != "" {
		result[DeviceTypeAndroid] = token
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no device token configured")
	}
	return result, nil
}

func (d *EnvBase) SaveDeviceTokenByKey(key, token, deviceType string) (string, error) {
	if normalizeDeviceType(deviceType) == PlatformAndroid {
		if token == os.Getenv("BARK_ANDROID_TOKEN") {
			return os.Getenv("BARK_KEY"), nil
		}
		return "nil", fmt.Errorf("device token is invalid")
	}
	if token == os.Getenv("BARK_DEVICE_TOKEN") {
		return os.Getenv("BARK_KEY"), nil
	}
	return "nil", fmt.Errorf("device token is invalid")
}

func (d *EnvBase) DeleteDeviceByKey(key string) error {
	return fmt.Errorf("not supported")
}

func (d *EnvBase) Close() error {
	return nil
}
