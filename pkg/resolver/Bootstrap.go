package resolver

import (
	"ccdns/initialize/conf"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/levigross/grequests/v2"
)

// BootstrapIfNeeded 解析器启动时调用。
// controllerAddr 从本地 config 读取
func BootstrapIfNeeded(controllerAddr string, controllerPort int) (*Credentials, error) {
	// 1. 本地已有 credentials，直接返回
	creds, err := loadCredentials()
	if err == nil {
		fmt.Println("[auth] credentials found, skipping bootstrap")
		apiKey = creds.APIKey
		return creds, nil
	}

	fmt.Println("[auth] no credentials found, requesting bootstrap...")

	// 2. 向控制器申请（不带 body，控制器自己取来源 IP）
	creds, err = requestBootstrap(controllerAddr, controllerPort)
	if err != nil {
		return nil, fmt.Errorf("[auth] bootstrap failed: %w", err)
	}

	// 3. 持久化到本地
	if err := saveCredentials(creds); err != nil {
		return nil, fmt.Errorf("[auth] failed to save credentials: %w", err)
	}

	fmt.Println("[auth] bootstrap successful")
	apiKey = creds.APIKey // 存入包级变量
	return creds, nil
}

func requestBootstrap(controllerAddr string, controllerPort int) (*Credentials, error) {
	url := fmt.Sprintf("http://%s:%d/api/resolver/bootstrap", controllerAddr, controllerPort)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	data := map[string]int{
		"port": conf.Conf().Port,
	}
	resp, err := grequests.Post(ctx, url, grequests.JSON(data))
	if err != nil {
		err = fmt.Errorf("请求控制器 %s错误 请检查: %s", controllerAddr, err)
		return nil, err
	}

	body := resp.Bytes()

	switch resp.StatusCode {
	case http.StatusOK:
		// 继续处理
	case http.StatusForbidden:
		return nil, errors.New("this IP is not registered in the controller, add it in the management console first")
	case http.StatusConflict:
		return nil, errors.New("already activated but no local credentials found, reset status to pending in the management console")
	default:
		return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		APIKey string `json:"api_key"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &Credentials{
		APIKey:         result.APIKey,
		ControllerAddr: controllerAddr,
	}, nil
}
