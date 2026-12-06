package glb

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/qmuntal/draco-go/draco"
	"github.com/qmuntal/gltf"
)

const dracoExtension = "KHR_draco_mesh_compression"

func Decompress(path string) error {
	doc, err := gltf.Open(path)
	if err != nil {
		return fmt.Errorf("open GLB: %w", err)
	}
	for _, mesh := range doc.Meshes {
		for _, primitive := range mesh.Primitives {
			ext, ok := primitive.Extensions[dracoExtension]
			if !ok {
				continue
			}
			fields, err := extensionFields(ext)
			if err != nil {
				return err
			}
			bufferView, ok := number(fields["bufferView"])
			if !ok || bufferView < 0 || bufferView >= len(doc.BufferViews) {
				return errors.New("invalid Draco bufferView")
			}
			view := doc.BufferViews[bufferView]
			data := doc.Buffers[view.Buffer].Data[view.ByteOffset : view.ByteOffset+view.ByteLength]
			decoded := draco.NewMesh()
			if err := draco.NewDecoder().DecodeMesh(decoded, data); err != nil {
				return fmt.Errorf("decode Draco mesh: %w", err)
			}
			attrs, ok := fields["attributes"].(map[string]any)
			if !ok {
				return errors.New("invalid Draco attributes")
			}
			for name, rawID := range attrs {
				id, ok := number(rawID)
				if !ok {
					return fmt.Errorf("invalid Draco attribute ID for %s", name)
				}
				attr := decoded.AttrByUniqueID(uint32(id))
				if attr == nil {
					return fmt.Errorf("draco attribute %s (%d) not found", name, id)
				}
				rawValues, dataOK := decoded.AttrData(attr, nil)
				values, ok := rawValues.([]float32)
				if !dataOK || !ok {
					return fmt.Errorf("unsupported Draco data type for %s", name)
				}
				accessorIndex := primitive.Attributes[name]
				doc.Accessors[accessorIndex] = newFloatAccessor(doc, values, int(attr.NumComponents()), name == "POSITION")
			}
			indices := make([]uint32, decoded.NumFaces()*3)
			decoded.Faces(indices)
			accessorIndex := len(doc.Accessors)
			if primitive.Indices != nil {
				accessorIndex = *primitive.Indices
			}
			if accessorIndex == len(doc.Accessors) {
				doc.Accessors = append(doc.Accessors, nil)
			}
			doc.Accessors[accessorIndex] = newUint32Accessor(doc, indices)
			primitive.Indices = ptr(accessorIndex)
			delete(primitive.Extensions, dracoExtension)
		}
	}
	doc.ExtensionsUsed = remove(doc.ExtensionsUsed, dracoExtension)
	doc.ExtensionsRequired = remove(doc.ExtensionsRequired, dracoExtension)
	if err := gltf.SaveBinary(doc, path); err != nil {
		return fmt.Errorf("write decompressed GLB: %w", err)
	}
	return nil
}

func extensionFields(ext any) (map[string]any, error) {
	if fields, ok := ext.(map[string]any); ok {
		return fields, nil
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(fmt.Sprint(ext)), &fields); err != nil {
		return nil, fmt.Errorf("invalid Draco extension: %w", err)
	}
	return fields, nil
}

func newFloatAccessor(doc *gltf.Document, values []float32, components int, withBounds bool) *gltf.Accessor {
	b := doc.Buffers[0]
	align(b)
	offset := len(b.Data)
	for _, value := range values {
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], math.Float32bits(value))
		b.Data = append(b.Data, raw[:]...)
	}
	view := len(doc.BufferViews)
	doc.BufferViews = append(doc.BufferViews, &gltf.BufferView{Buffer: 0, ByteOffset: offset, ByteLength: len(values) * 4, ByteStride: components * 4, Target: 34962})
	b.ByteLength = len(b.Data)
	accessor := &gltf.Accessor{BufferView: ptr(view), ComponentType: gltf.ComponentFloat, Count: len(values) / components, Type: accessorType(components)}
	if withBounds {
		accessor.Min, accessor.Max = bounds(values, components)
	}
	return accessor
}

func newUint32Accessor(doc *gltf.Document, values []uint32) *gltf.Accessor {
	b := doc.Buffers[0]
	align(b)
	offset := len(b.Data)
	for _, value := range values {
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], value)
		b.Data = append(b.Data, raw[:]...)
	}
	view := len(doc.BufferViews)
	doc.BufferViews = append(doc.BufferViews, &gltf.BufferView{Buffer: 0, ByteOffset: offset, ByteLength: len(values) * 4, Target: 34963})
	b.ByteLength = len(b.Data)
	return &gltf.Accessor{BufferView: ptr(view), ComponentType: gltf.ComponentUint, Count: len(values), Type: gltf.AccessorScalar}
}

func align(b *gltf.Buffer) {
	for len(b.Data)%4 != 0 {
		b.Data = append(b.Data, 0)
	}
}

func number(value any) (int, bool) {
	n, ok := value.(float64)
	return int(n), ok && n == float64(int(n))
}

func accessorType(components int) gltf.AccessorType {
	switch components {
	case 1:
		return gltf.AccessorScalar
	case 2:
		return gltf.AccessorVec2
	case 3:
		return gltf.AccessorVec3
	case 4:
		return gltf.AccessorVec4
	default:
		return gltf.AccessorScalar
	}
}

func bounds(values []float32, components int) ([]float64, []float64) {
	minimum := make([]float64, components)
	maximum := make([]float64, components)
	for component := range minimum {
		minimum[component] = float64(values[component])
		maximum[component] = float64(values[component])
	}
	for index, value := range values {
		component := index % components
		number := float64(value)
		if number < minimum[component] {
			minimum[component] = number
		}
		if number > maximum[component] {
			maximum[component] = number
		}
	}
	return minimum, maximum
}

func ptr[T any](value T) *T { return &value }

func remove(values []string, target string) []string {
	out := values[:0]
	for _, value := range values {
		if value != target {
			out = append(out, value)
		}
	}
	return out
}
