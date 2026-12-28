package index

import "testing"

func TestModuleInventoryProjection(t *testing.T) {
	inventory := ModuleDiscoveryInventory{Manifests: []ModuleManifest{{"app/build.gradle", "java"}, {"web/go.mod", "go"}, {"web/package.json", "node"}}, AndroidModule: []string{"app"}, Dockerfiles: []string{"web/Dockerfile"}}
	mods := IndexedModulesFromInventory(t.TempDir(), inventory)
	if len(mods) != 2 || mods[0].Path != "app" || mods[0].Language != "android" || mods[0].HasDockerfile || mods[1].Language != "javascript" || !mods[1].HasDockerfile {
		t.Fatal(mods)
	}
}
