package glb

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qmuntal/gltf"
)

func TestDecompressProducesReadableGLB(t *testing.T) {
	input, err := os.ReadFile(filepath.Join("..", "..", "..", "models", "test-glb", "simple-draco.glb"))
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("test fixture is not present")
		}
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "output.glb")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Decompress(path); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Open(path)
	if err != nil {
		t.Fatalf("generated GLB is unreadable: %v", err)
	}
	for index, accessor := range doc.Accessors {
		if accessor.BufferView == nil {
			t.Fatalf("accessor %d has no bufferView", index)
		}
	}
	for _, mesh := range doc.Meshes {
		for _, primitive := range mesh.Primitives {
			if _, ok := primitive.Extensions[dracoExtension]; ok {
				t.Fatal("generated GLB still contains Draco extension")
			}
			for _, accessor := range primitive.Attributes {
				if doc.Accessors[accessor].Type == gltf.AccessorScalar {
					t.Fatal("generated vertex accessor is scalar")
				}
			}
			position := doc.Accessors[primitive.Attributes["POSITION"]]
			if len(position.Min) != 3 || len(position.Max) != 3 {
				t.Fatal("generated POSITION accessor has no bounds")
			}
		}
	}
}

func TestDecompressRejectsInvalidGLB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.glb")
	if err := os.WriteFile(path, []byte("not a GLB"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Decompress(path); err == nil {
		t.Fatal("expected invalid GLB error")
	}
}

func TestAccessorType(t *testing.T) {
	tests := []struct {
		components int
		want       gltf.AccessorType
	}{
		{1, gltf.AccessorScalar},
		{2, gltf.AccessorVec2},
		{3, gltf.AccessorVec3},
		{4, gltf.AccessorVec4},
		{5, gltf.AccessorScalar},
	}

	for _, test := range tests {
		if got := accessorType(test.components); got != test.want {
			t.Errorf("accessorType(%d) = %v, want %v", test.components, got, test.want)
		}
	}

}

func TestNormalizeTextureSources(t *testing.T) {
	doc := &gltf.Document{
		Images: []*gltf.Image{{}},
		Textures: []*gltf.Texture{{
			Extensions: gltf.Extensions{
				"EXT_texture_webp": map[string]any{"source": float64(0)},
			},
		}},
	}

	normalizeTextureSources(doc)

	if doc.Textures[0].Source == nil || *doc.Textures[0].Source != 0 {
		t.Fatal("expected WebP extension source to populate texture source")
	}
}
