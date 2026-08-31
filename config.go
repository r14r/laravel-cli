package main

const (
	DefaultVersion          = "2.3.6"
	DefaultSFTPTarget       = "5700768.swh.strato-hosting.eu@ssh.strato.de"
	DefaultRemoteBaseSFTP   = "s"
	DefaultRemoteBaseRsync  = "/mnt/web405/d1/68/5700768/htdocs/s"
	FolderDist              = "../app.dist"
)

var DefaultExcludes = []string{
	".git", ".venv", "venv", "node_modules", "__pycache__", ".DS_Store",
	".env.*", ".envrc", ".set_env", "*.pyc", "*.pyo", "*.tmp", "*.log",
	"/storage/app/videos.additional",
}

var ProjectExcludes = map[string][]string{
	"laravel": {
		"/bootstrap/cache/*",
		"/storage/framework/cache/data/*",
		"/storage/framework/sessions/*",
		"/storage/framework/views/*",
		"/storage/debugbar/*",
		"/storage/logs/*",
		"/vendor",
		"/database/*.sqlite",
		"/database/database.sqlite",
		"/storage/app/videos/topten",
		"/storage/app/videos.additional",
	},
	"django": {
		"*.sqlite3",
		"/staticfiles",
		"/media",
	},
	"fastapi": {
		".pytest_cache",
		"htmlcov",
		".coverage",
	},
	"vue": {
		"dist",
		".nuxt",
		".output",
	},
	"linedance": {
		"/storage/app/videos/topten/*",
		"/storage/app/videos/topten.videos/*",
		"/storage/app/videos/videos.additional/*",
	},
}

type UploadItem struct {
	LocalFile  string
	RemoteFile string
	Size       int64
}
