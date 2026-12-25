package version

// Version 是 GoCLI 构建版本号，发布构建可通过 -ldflags 注入：
//
//	-ldflags "-X gocli/internal/version.Version=v0.2.0"
var Version = "dev"
