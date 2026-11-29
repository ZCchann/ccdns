package version

import "runtime"

var (
	// 由编译参数注入
	Version   = "dev"
	GitCommit = "unknown"
	GitBranch = "unknown"
	BuildTime = "unknown"
	BuildBy   = "unknown"
)

// Info 返回完整版本信息
type Info struct {
	Version   string `json:"version"`
	GitCommit string `json:"git_commit"`
	GitBranch string `json:"git_branch"`
	BuildTime string `json:"build_time"`
	BuildBy   string `json:"build_by"`
	GoVersion string `json:"go_version"`
}

func Get() Info {
	return Info{
		Version:   Version,
		GitCommit: GitCommit,
		GitBranch: GitBranch,
		BuildTime: BuildTime,
		BuildBy:   BuildBy,
		GoVersion: runtime.Version(),
	}
}
