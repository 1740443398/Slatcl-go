package fetch

import "testing"

// 镜像改写只能换主机，路径必须原样保留，否则 SHA1 校验会对不上。
func TestMirrorKeepsPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			"https://piston-meta.mojang.com/mc/game/version_manifest_v2.json",
			"https://bmclapi2.bangbang93.com/mc/game/version_manifest_v2.json",
		},
		{
			"https://piston-data.mojang.com/v1/objects/aa/bb/client.jar",
			"https://bmclapi2.bangbang93.com/v1/objects/aa/bb/client.jar",
		},
		{
			"https://resources.download.minecraft.net/ab/cd/hash",
			"https://bmclapi2.bangbang93.com/assets/ab/cd/hash",
		},
		{
			"https://libraries.minecraft.net/org/lwjgl/lwjgl/3.3.3/lwjgl-3.3.3.jar",
			"https://bmclapi2.bangbang93.com/maven/org/lwjgl/lwjgl/3.3.3/lwjgl-3.3.3.jar",
		},
		{"", ""},
		{"https://example.com/x.jar", "https://example.com/x.jar"},
	}
	for _, c := range cases {
		if got := Mirror(c.in); got != c.want {
			t.Errorf("Mirror(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}
