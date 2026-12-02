package conf

import (
	"errors"
	"log"
	"os"
	"reflect"
	"sync"

	"github.com/bytedance/sonic"
)

type (
	conf struct {
		Debug          bool       `json:"debug"            desc:"是否开启调试模式"`
		LocalIP        string     `json:"local_ip"         desc:"本机IP"`
		Port           int        `json:"port"             desc:"对外端口"`
		ControllerIP   string     `json:"controller_ip"    desc:"控制端IP"`
		ControllerPort int        `json:"controller_port"    desc:"控制端端口"`
		DNS            Dns        `json:"dns_records"      desc:"DNS配置"`
		Clickhouse     clickhouse `json:"clickhouse"       desc:"clickhouse配置"`
	}
	Dns struct {
		Port    string `json:"port"             desc:"DNS端口"`
		DohPort string `json:"doh_port"         desc:"DoH端口"`
		DohPath string `json:"doh_path"         desc:"DoH链接"`
	}
	clickhouse struct {
		Host     string `json:"host"             desc:"clickhouse主机"`
		Port     int    `json:"port"             desc:"clickhouse端口"`
		Username string `json:"username"         desc:"clickhouse用户名"`
		Password string `json:"password"         desc:"clickhouse密码"`
		Database string `json:"database"         desc:"clickhouse数据库名称"`
	}
)

var (
	c    = new(conf)
	lock = new(sync.RWMutex)
)

func Init(file string) {
	err := BindJSON(file, &c)
	if err != nil {
		log.Println("初始化配置文件失败: ", err)
	}
}

func Conf() *conf {
	lock.RLock()
	defer lock.RUnlock()
	return c
}

func BindJSON(file string, v any) error {
	if reflect.TypeOf(v).Kind() != reflect.Ptr {
		return errors.New("`v` must be a pointer")
	}

	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	err = sonic.Unmarshal(b, v)
	return err
}
