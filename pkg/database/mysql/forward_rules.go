package mysql

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// DNSForwardRule DNS转发规则结构体
type DNSForwardRule struct {
	ID                 int       `json:"id" gorm:"primaryKey;autoIncrement"`
	Name               string    `json:"name" gorm:"type:varchar(100);not null"`
	Pattern            string    `json:"pattern" gorm:"type:varchar(255);not null;index:idx_pattern,length:100"` // 域名名称
	MatchType          string    `json:"match_type" gorm:"type:varchar(20);not null;default:exact"`
	UpstreamDns        JSONArray `json:"upstream_dns" gorm:"type:text"`                                      // 上游DNS
	UpstreamType       string    `json:"upstream_type" gorm:"type:varchar(20);not null;default:round_robin"` // 上游解析类型
	EnabledUpstreamGFW bool      `json:"enabled_upstream_gfw" gorm:"type:tinyint(1);not null;default:0;index:idx_disabled"`
	UpstreamGFWType    string    `json:"upstream_gfw_type" binding:"required,oneof=rtt round_robin race" gorm:"type:varchar(20);not null;default:rtt"`
	UpstreamGFWDNS     JSONArray `json:"upstream_gfw_dns" gorm:"type:text"`
	Priority           int       `json:"priority" gorm:"type:int;not null;default:100;index:idx_priority"`
	Enabled            bool      `json:"enabled" gorm:"type:tinyint(1);not null;default:1;index:idx_enabled"`
	Description        string    `json:"description" gorm:"type:varchar(500)"`
	DefaultTTL         uint32    `json:"default_ttl"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (DNSForwardRule) TableName() string {
	return "dns_forward_rules"
}

// JSONArray 自定义类型，用于在 TEXT 字段中存储 JSON 数组
type JSONArray []string

// Value 实现 driver.Valuer 接口
func (j JSONArray) Value() (driver.Value, error) {
	if len(j) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(j)
	return string(b), err
}

// Scan 实现 sql.Scanner 接口
func (j *JSONArray) Scan(value interface{}) error {
	if value == nil {
		*j = []string{}
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("类型断言失败")
	}

	if len(bytes) == 0 {
		*j = []string{}
		return nil
	}

	return json.Unmarshal(bytes, j)
}
