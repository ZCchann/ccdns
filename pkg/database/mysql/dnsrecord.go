package mysql

import (
	"time"
)

// DNSRecord mysql结构体
type DNSRecord struct {
	ID        int       `json:"id" gorm:"primaryKey;autoIncrement"`
	ZoneID    int       `json:"zone_id" gorm:"index:idx_zone_host"`
	Zone      string    `json:"zone" gorm:"index:idx_zone_host"` // 域名区域，如 example.com
	Host      string    `json:"host"`                            // 主机名，如 www, mail, @(代表根域名)
	Type      string    `gorm:"default:A" json:"type"`           // 记录类型：A, AAAA, CNAME, MX, TXT, NS, PTR
	Data      string    `json:"data"`                            // 记录数据：IP地址、域名等
	TTL       uint32    `gorm:"default:600" json:"ttl"`          // 生存时间
	Priority  int       `json:"priority"`                        // 优先级(用于MX记录)
	Enabled   bool      `gorm:"default:true" json:"enabled"`     // 是否启用
	CreatedAt time.Time `json:"created_at"`                      // 创建时间
	UpdatedAt time.Time `json:"updated_at"`                      // 更新时间
	Email     string    `json:"email"`                           // 用户邮箱
	Comment   string    `json:"comment"`                         // 备注说明
}
