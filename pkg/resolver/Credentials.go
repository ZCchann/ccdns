package resolver

import (
	"encoding/json"
	"errors"
	"os"
)

const credentialsFile = "./conf/credentials.json"

var apiKey string

type Credentials struct {
	APIKey         string `json:"api_key"`
	ControllerAddr string `json:"controller_addr"`
}

func loadCredentials() (*Credentials, error) {
	data, err := os.ReadFile(credentialsFile)
	if err != nil {
		return nil, err
	}
	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, err
	}
	if creds.APIKey == "" {
		return nil, errors.New("api_key is empty")
	}
	return &creds, nil
}

func saveCredentials(creds *Credentials) error {
	// 确保目录存在
	if err := os.MkdirAll("./conf/", 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	// 0600：只有本用户可读，保护 key
	return os.WriteFile(credentialsFile, data, 0600)
}

func GetAPIKey() string {
	return apiKey
}
