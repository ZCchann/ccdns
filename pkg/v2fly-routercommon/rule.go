package v2fly_routercommon

import (
	"ccdns/initialize/conf"
	"ccdns/initialize/version"
	"ccdns/pkg/logger"
	"ccdns/pkg/resolver"
	"ccdns/pkg/utils"
	"context"
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/bytedance/sonic"
	"github.com/levigross/grequests/v2"
)

// V2flyRules 数据库模型
type V2flyRules struct {
	ID             int      `json:"id" gorm:"primaryKey;autoIncrement"`
	CnList         []string `json:"cn_list" gorm:"serializer:json;type:text"`
	OverseasList   []string `json:"overseas_list" gorm:"serializer:json;type:text"`
	ForcedCN       []string `json:"forced_cn" gorm:"serializer:json;type:text"`
	ForcedOverseas []string `json:"forced_overseas" gorm:"serializer:json;type:text"`
}

// V2flyRule 全局规则管理器
type V2flyRule struct {
	cnList         []string
	overseasList   []string
	forcedCn       []string
	forcedOverseas []string
	rw             sync.RWMutex
}

// 全局规则实例
var GlobalRule *V2flyRule

// init 初始化全局规则
func init() {
	GlobalRule = &V2flyRule{
		cnList:         make([]string, 0),
		overseasList:   make([]string, 0),
		forcedCn:       make([]string, 0),
		forcedOverseas: make([]string, 0),
	}
}

// LoadRules 加载规则到内存
func (r *V2flyRule) LoadRules(cnList, overseasList, forcedCn, forcedOverseas []string) {
	r.rw.Lock()
	defer r.rw.Unlock()

	r.cnList = cnList
	r.overseasList = overseasList
	r.forcedCn = forcedCn
	r.forcedOverseas = forcedOverseas

	logger.Info("已加载国内规则: ", cnList)
	logger.Info("已加载海外规则: ", overseasList)
	logger.Info("已加载强制国内规则: ", forcedCn)
	logger.Info("已加载海外规则: ", forcedOverseas)
}

// GetCnList 获取国内规则列表
func (r *V2flyRule) GetCnList() []string {
	r.rw.RLock()
	defer r.rw.RUnlock()
	return r.cnList
}

// GetOverseasList 获取海外规则列表
func (r *V2flyRule) GetOverseasList() []string {
	r.rw.RLock()
	defer r.rw.RUnlock()
	return r.overseasList
}

// GetForcedOverseas 获取优先海外规则
func (r *V2flyRule) GetForcedOverseas() []string {
	r.rw.RLock()
	defer r.rw.RUnlock()
	return r.forcedOverseas
}

// GetForcedCN 获取优先国内规则
func (r *V2flyRule) GetForcedCN() []string {
	r.rw.RLock()
	defer r.rw.RUnlock()
	return r.forcedCn
}

// Rule DNS走向规则
// 当结果为true 走向海外DNS
func Rule(domain string) bool {
	// 1. 优先海外
	if router(GlobalRule.GetForcedOverseas(), domain) {
		logger.Debug("域名: ", domain, " 触发了优先海外DNS")
		return true
	}
	// 2. 优先国内
	if router(GlobalRule.GetForcedCN(), domain) {
		logger.Debug("域名: ", domain, " 触发了优先国内DNS")
		return false
	}

	// 3. 默认海外
	if router(GlobalRule.GetOverseasList(), domain) {
		logger.Debug("域名: ", domain, " 触发了默认海外DNS")
		return true
	}

	// 4. 默认国内
	if router(GlobalRule.GetCnList(), domain) {
		logger.Debug("域名: ", domain, " 触发了默认国内DNS")
		return false
	}

	logger.Debug("域名: ", domain, " 未命中规则 使用默认DNS")
	return false
}

// router 规则匹配
func router(routeList []string, domain string) bool {
	for _, route := range routeList {
		if Reader.MatchDomain(route, domain) {
			return true
		}
	}
	return false
}

// GetCodeList 从控制端获取转发规则并加载到内存
func GetCodeList() error {
	cacheFile := "v2fly-router.json"
	url := fmt.Sprintf("http://%s:5100/api/resolver/get_all_geosite_codes", conf.Conf().ControllerIP)
	// 获取节点版本信息
	v := version.Get()

	resp, err := grequests.Get(context.Background(), url,
		grequests.FromRequestOptions(&grequests.RequestOptions{
			Headers: map[string]string{
				"X-API-Key": resolver.GetAPIKey(),
				// 上报节点版本信息
				"X-Node-Version": v.Version,
				"X-Git-Commit":   v.GitCommit,
			},
		}),
	)
	if err != nil {
		log.Printf("获取DNS转发规则列表失败: %v, 尝试加载本地缓存", err)
		return loadRulesFromCache(cacheFile)
	}

	if !resp.Ok {
		log.Printf("获取DNS转发规则失败，HTTP状态码: %d, 尝试加载本地缓存", resp.StatusCode)
		return loadRulesFromCache(cacheFile)
	}

	var data V2flyRules
	if err := resp.JSON(&data); err != nil {
		log.Printf("JSON序列化DNS转发规则列表失败: %v, 尝试加载本地缓存", err)
		return loadRulesFromCache(cacheFile)
	}

	// 加载规则到内存
	GlobalRule.LoadRules(data.CnList, data.OverseasList, data.ForcedCN, data.ForcedOverseas)

	// 保存一份到本地文件
	err = utils.SaveFiles(data, cacheFile)
	if err != nil {
		return fmt.Errorf("保存DNS海外规则失败: %v", err)
	} else {
		log.Printf("✅ 规则已缓存到本地: %s", cacheFile)
	}
	return nil
}

// loadRulesFromCache 从本地文件加载规则
func loadRulesFromCache(cacheFile string) error {
	log.Printf("尝试从本地文件加载规则: %s", cacheFile)
	path := "./conf/rules/"
	// 检查文件是否存在
	if _, err := os.Stat(path + cacheFile); os.IsNotExist(err) {
		return fmt.Errorf("❌ 本地缓存文件不存在: %s, 无法加载规则", cacheFile)
	}

	// 读取文件
	data, err := os.ReadFile(path + cacheFile)
	if err != nil {
		return fmt.Errorf("❌ 读取本地缓存失败: %v", err)
	}

	// 解析 JSON
	var rules V2flyRules
	if err := sonic.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("❌ 解析本地缓存失败: %v", err)
	}

	// 验证规则有效性
	if len(rules.OverseasList) == 0 {
		return fmt.Errorf("❌ 本地缓存中的规则为空")
	}

	// 加载到内存
	GlobalRule.LoadRules(rules.CnList, rules.OverseasList, rules.ForcedCN, rules.ForcedOverseas)
	log.Printf("✅ 从本地缓存加载了 %d 条优先国内规则,%d 条优先海外规则, %d 条国内规则,%d 条海外规则, （降级模式）", len(rules.ForcedCN), len(rules.ForcedOverseas), len(rules.CnList), len(rules.OverseasList))

	return nil
}
