package skills

// Resource 表示 Skill 目录下可按需读取的附加资源。
type Resource struct {
	Path string
	Size int64
}

// Skill 表示一个可加载的专业能力。
type Skill struct {
	Name        string
	Description string
	Path        string
	Content     string
	Dir         string
	Resources   []Resource
}
