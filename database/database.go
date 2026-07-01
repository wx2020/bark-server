package database

const (
	PlatformIOS     = "ios"
	PlatformAndroid = "android"
)

// Database defines all of the db operation
type Database interface {
	CountAll() (int, error)                                          //Get db records count
	DeviceTokenByKey(key string) (string, error)                     //Get specified device's token (ios for backward compat)
	DeviceTokensByKey(key string) (map[string]string, error)         //Get all platform tokens for a key
	SaveDeviceTokenByKey(key, token, platform string) (string, error) //Create or update specified devices's token
	DeleteDeviceByKey(key string) error                              //Delete all tokens for a key
	Close() error                                                    //Close the database
}
