package mysql

import (
	"time"
)

func (DNSZone) TableName() string {
	return "dns_zones_test"
}

type DNSZone struct {
	ID               int       `json:"id" gorm:"primaryKey;autoIncrement"`
	Zone             string    `gorm:"type:varchar(191);not null;index" json:"zone" binding:"required"`
	RecursionEnabled bool      `json:"recursion_enabled"`
	IPV6Enabled      bool      `json:"ipv6_enabled"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	Comment          string    `json:"comment" `
}

// UpdateDNSZoneRequest 更新用结构体
type UpdateDNSZoneRequest struct {
	ID               int     `json:"id" binding:"required"`
	Zone             *string `json:"zone"`
	RecursionEnabled *bool   `json:"recursion_enabled"`
	Comment          *string `json:"comment"`
}
