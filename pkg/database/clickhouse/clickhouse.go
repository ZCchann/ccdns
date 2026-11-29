package clickhouse

import (
	"ccdns/initialize/conf"
	"fmt"
	"log"

	"gorm.io/driver/clickhouse"
	"gorm.io/gorm"
)

var clickhouseDB *gorm.DB

func InitClickHouse() {
	config := conf.Conf().Clickhouse
	dsn := fmt.Sprintf("clickhouse://%s:%s@%s:%d/%s?dial_timeout=10s&read_timeout=20s",
		config.Username,
		config.Password,
		config.Host,
		config.Port,
		config.Database)
	DB, err := gorm.Open(clickhouse.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect clickhouse: %v", err)
	}
	clickhouseDB = DB
	log.Println("✅ GORM ClickHouse connected.")
}

func GetClickHouseDB() *gorm.DB {
	return clickhouseDB
}
