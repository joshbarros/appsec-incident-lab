package httpapi

import "os"

func getOSEnv(key string) string {
	return os.Getenv(key)
}
