package download

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestVersionGreater(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"26.4", "1.21.4", true},
		{"1.21.4", "1.20.1", true},
		{"1.20.1", "1.8.9", true},
		{"1.8.9", "1.7.10", true},
		{"1.20", "1.20.1", false},
		{"1.20.1", "1.20", true},
		{"26.4-rc-1", "26.3.1", true},
	}
	for _, c := range cases {
		if got := versionGreater(c.a, c.b); got != c.want {
			t.Errorf("versionGreater(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestReadInstallerVersionJSONBytes_ModernForge(t *testing.T) {
	// 现代 Forge：version.json 在 jar 根
	versionJSON := []byte(`{"id":"1.20.1-forge-47.0.35","inheritsFrom":"1.20.1","mainClass":"cpw.mods.bootstraplauncher.BootstrapLauncher"}`)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("version.json")
	w.Write(versionJSON)
	zw.Close()

	got, err := ReadInstallerVersionJSONBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(got, versionJSON) {
		t.Errorf("got %s want %s", got, versionJSON)
	}
}

func TestReadInstallerVersionJSONBytes_LegacyForge(t *testing.T) {
	// 老版 Forge：versionInfo 内嵌在 install_profile.json
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("install_profile.json")
	w.Write([]byte(`{"versionInfo":{"id":"1.12.2-forge","inheritsFrom":"1.12.2","mainClass":"net.minecraftforge.client.ForgeHooksClient"}}`))
	zw.Close()

	got, err := ReadInstallerVersionJSONBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Contains(got, []byte("1.12.2-forge")) {
		t.Errorf("versionInfo not extracted: %s", got)
	}
}

func TestReadInstallerVersionJSONBytes_Missing(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("readme.txt")
	w.Write([]byte("no version here"))
	zw.Close()

	if _, err := ReadInstallerVersionJSONBytes(buf.Bytes()); err == nil {
		t.Error("expected error for jar without version.json")
	}
}

func TestMakePlan_Fabric(t *testing.T) {
	p, err := MakePlan(t.Context(), LoaderFabric, "1.20.1", "0.20.1")
	if err != nil {
		t.Fatal(err)
	}
	if p.VersionID != "fabric-loader-0.20.1-1.20.1" {
		t.Errorf("VersionID=%q", p.VersionID)
	}
	if p.VersionURL == "" || p.NeedJava {
		t.Errorf("Fabric should use direct version JSON, got %+v", p)
	}
}

func TestMakePlan_OptiFine(t *testing.T) {
	p, err := MakePlan(t.Context(), LoaderOptiFine, "1.20.1", "HD_U|I5")
	if err != nil {
		t.Fatal(err)
	}
	want := bmcl + "/optifine/1.20.1/HD_U/I5"
	if p.JarURL != want || !p.NeedJava {
		t.Errorf("JarURL=%q want %q, NeedJava=%v", p.JarURL, want, p.NeedJava)
	}
	// 预览版：type=HD_U_I5, patch=pre4
	p2, err := MakePlan(t.Context(), LoaderOptiFine, "1.20.1", "HD_U_I5|pre4")
	if err != nil {
		t.Fatal(err)
	}
	want2 := bmcl + "/optifine/1.20.1/HD_U_I5/pre4"
	if p2.JarURL != want2 {
		t.Errorf("preview JarURL=%q want %q", p2.JarURL, want2)
	}
}

func TestMakePlan_NeoForge(t *testing.T) {
	p, err := MakePlan(t.Context(), LoaderNeoForge, "1.21.1", "21.1.137")
	if err != nil {
		t.Fatal(err)
	}
	want := bmcl + "/maven/net/neoforged/neoforge/21.1.137/neoforge-21.1.137-installer.jar"
	if p.JarURL != want {
		t.Errorf("JarURL=%q want %q", p.JarURL, want)
	}
}
