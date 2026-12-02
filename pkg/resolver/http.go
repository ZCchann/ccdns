package resolver

import (
	"ccdns/initialize/version"
	"fmt"
	"net/http"
	"time"
)

func Heartbeat(controllerIP string, controllerPort int) error {
	url := fmt.Sprintf("http://%s:%d/api/resolver/ping", controllerIP, controllerPort)
	v := version.Get()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", GetAPIKey())
	req.Header.Set("X-Node-Version", v.Version)
	req.Header.Set("X-Git-Commit", v.GitCommit)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s 心跳返回非200状态: %d", controllerIP, resp.StatusCode)
	}
	return nil
}
