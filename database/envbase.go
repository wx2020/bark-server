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

func (d *EnvBase) DeviceTokenByKey(key string) (string, error) {
	if key == os.Getenv("BARK_KEY") {
		return os.Getenv("BARK_DEVICE_TOKEN"), nil
	}
	return "nil", fmt.Errorf("key not found")
}

func (d *EnvBase) DeviceTokensByKey(key string) (map[string]string, error) {
	if key == os.Getenv("BARK_KEY") {
		result := make(map[string]string)
		if token := os.Getenv("BARK_DEVICE_TOKEN"); token != "" {
			result[PlatformIOS] = token
		}
		if token := os.Getenv("BARK_ANDROID_TOKEN"); token != "" {
			result[PlatformAndroid] = token
		}
		if len(result) == 0 {
			return nil, fmt.Errorf("no device token configured")
		}
		return result, nil
	}
	return nil, fmt.Errorf("key not found")
}

func (d *EnvBase) SaveDeviceTokenByKey(key, token, platform string) (string, error) {
	switch platform {
	case PlatformAndroid:
		if token == os.Getenv("BARK_ANDROID_TOKEN") {
			return os.Getenv("BARK_KEY"), nil
		}
	default:
		if token == os.Getenv("BARK_DEVICE_TOKEN") {
			return os.Getenv("BARK_KEY"), nil
		}
	}
	return "nil", fmt.Errorf("device token is invalid")
}

func (d *EnvBase) DeleteDeviceByKey(key string) error {
	return fmt.Errorf("not supported")
}

func (d *EnvBase) Close() error {
	return nil
}
