package utils

import (
	"fmt"
	"github.com/bytedance/sonic"
	"log"
	"os"
)

// SaveFiles 将json存储为文件
func SaveFiles(jsonData any, filename string) error {
	path := "./conf/rules/"
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}

	data, err := sonic.MarshalIndent(jsonData, "", "  ")
	if err != nil {
		return err
	}
	// 0600：只有本用户可读，保护 key
	return os.WriteFile(path+filename, data, 0600)
}

func LoadFromCache[T any](cacheFile string, loader func([]T) error) error {
	log.Printf("尝试从本地文件加载缓存: %s", cacheFile)

	path := "./conf/rules/"
	fullPath := path + cacheFile

	// 1. 检查文件是否存在
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		return fmt.Errorf("❌ 本地缓存文件不存在: %s", cacheFile)
	}

	// 2. 读取文件
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("❌ 读取本地缓存失败: %v", err)
	}

	// 3. 解析 JSON
	var items []T
	if err := sonic.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("❌ 解析本地缓存失败: %v", err)
	}

	// 4. 校验数据
	if len(items) == 0 {
		return fmt.Errorf("❌ 本地缓存数据为空")
	}

	// 5. 交给外部处理（核心抽象点）
	if err := loader(items); err != nil {
		return fmt.Errorf("❌ 加载数据到内存失败: %v", err)
	}

	log.Printf("✅ 从本地缓存加载了 %d 条数据（降级模式）", len(items))
	return nil
}
