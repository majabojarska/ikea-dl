package glb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"

	"github.com/qmuntal/draco-go/draco"
	"github.com/qmuntal/gltf"
	_ "golang.org/x/image/webp"
	_ "image/jpeg"
)

const dracoExtension = "KHR_draco_mesh_compression"

func Decompress(path string) error {
	doc, err := gltf.Open(path)
	if err != nil {
		return fmt.Errorf("open GLB: %w", err)
	}

	normalizeTextureSources(doc)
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
			if view == nil || view.Buffer < 0 || view.Buffer >= len(doc.Buffers) || !validRange(len(doc.Buffers[view.Buffer].Data), view.ByteOffset, view.ByteLength) {
				return errors.New("invalid Draco bufferView range")
			}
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
				accessorIndex, ok := primitive.Attributes[name]
				if !ok || accessorIndex < 0 || accessorIndex >= len(doc.Accessors) {
					return fmt.Errorf("invalid accessor for Draco attribute %s", name)
				}
				rawValues, dataOK := decoded.AttrData(attr, nil)
				if !dataOK {
					return fmt.Errorf("unsupported Draco data type for %s", name)
				}
				switch values := rawValues.(type) {
				case []float32:
					if err := replaceFloatAccessor(doc, accessorIndex, values, int(attr.NumComponents()), name == "POSITION"); err != nil {
						return fmt.Errorf("attribute %s: %w", name, err)
					}
				case []uint8:
					if err := replaceUint8Accessor(doc, accessorIndex, values, int(attr.NumComponents()), name == "COLOR_0"); err != nil {
						return fmt.Errorf("attribute %s: %w", name, err)
					}
				case []uint16:
					if err := replaceUint16Accessor(doc, accessorIndex, values, int(attr.NumComponents()), name == "COLOR_0"); err != nil {
						return fmt.Errorf("attribute %s: %w", name, err)
					}
				default:
					return fmt.Errorf("unsupported Draco data type for %s: %T", name, rawValues)
				}
			}
			indices := make([]uint32, decoded.NumFaces()*3)
			decoded.Faces(indices)
			accessorIndex := len(doc.Accessors)
			if primitive.Indices != nil {
				accessorIndex = *primitive.Indices
			}
			if accessorIndex < 0 || accessorIndex > len(doc.Accessors) {
				return errors.New("invalid Draco indices accessor")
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

func NormalizeTextures(path string) error {
	doc, err := gltf.Open(path)
	if err != nil {
		return nil
	}
	normalizeTextureSources(doc)
	buffer := doc.Buffers[0]
	for _, imageData := range doc.Images {
		if imageData.BufferView == nil || imageData.MimeType != "image/webp" {
			continue
		}
		view := doc.BufferViews[*imageData.BufferView]
		data := buffer.Data[view.ByteOffset : view.ByteOffset+view.ByteLength]
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("decode WebP texture: %w", err)
		}
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, decoded); err != nil {
			return fmt.Errorf("encode PNG texture: %w", err)
		}
		align(buffer)
		offset := len(buffer.Data)
		buffer.Data = append(buffer.Data, encoded.Bytes()...)
		buffer.ByteLength = len(buffer.Data)
		viewIndex := len(doc.BufferViews)
		doc.BufferViews = append(doc.BufferViews, &gltf.BufferView{Buffer: 0, ByteOffset: offset, ByteLength: encoded.Len()})
		imageData.BufferView = &viewIndex
		imageData.MimeType = "image/png"
	}
	for _, texture := range doc.Textures {
		delete(texture.Extensions, "EXT_texture_webp")
	}
	doc.ExtensionsUsed = remove(doc.ExtensionsUsed, "EXT_texture_webp")
	doc.ExtensionsRequired = remove(doc.ExtensionsRequired, "EXT_texture_webp")
	if err := gltf.SaveBinary(doc, path); err != nil {
		return fmt.Errorf("write normalized GLB: %w", err)
	}
	return nil
}

func ApproximateColors(path string) error {
	doc, err := gltf.Open(path)
	if err != nil {
		return fmt.Errorf("open GLB: %w", err)
	}
	normalizeTextureSources(doc)
	colors := make(map[int][4]float64)
	for index, imageData := range doc.Images {
		if imageData.BufferView == nil {
			continue
		}
		if *imageData.BufferView < 0 || *imageData.BufferView >= len(doc.BufferViews) {
			continue
		}
		view := doc.BufferViews[*imageData.BufferView]
		if view == nil || view.Buffer < 0 || view.Buffer >= len(doc.Buffers) || !validRange(len(doc.Buffers[view.Buffer].Data), view.ByteOffset, view.ByteLength) {
			continue
		}
		data := doc.Buffers[view.Buffer].Data[view.ByteOffset : view.ByteOffset+view.ByteLength]
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			continue
		}
		colors[index] = averageColor(decoded)
	}
	for _, material := range doc.Materials {
		if material.PBRMetallicRoughness == nil || material.PBRMetallicRoughness.BaseColorTexture == nil {
			continue
		}
		texture := doc.Textures[material.PBRMetallicRoughness.BaseColorTexture.Index]
		if texture.Source == nil {
			continue
		}
		if color, ok := colors[*texture.Source]; ok {
			material.PBRMetallicRoughness.BaseColorFactor = &color
		}
	}
	if err := gltf.SaveBinary(doc, path); err != nil {
		return fmt.Errorf("write approximate colors: %w", err)
	}
	return nil
}

func averageColor(img image.Image) [4]float64 {
	bounds := img.Bounds()
	var sums [4]uint64
	var count uint64
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 4 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 4 {
			r, g, b, a := img.At(x, y).RGBA()
			sums[0] += uint64(r)
			sums[1] += uint64(g)
			sums[2] += uint64(b)
			sums[3] += uint64(a)
			count++
		}
	}
	return [4]float64{float64(sums[0]) / float64(count) / 65535, float64(sums[1]) / float64(count) / 65535, float64(sums[2]) / float64(count) / 65535, float64(sums[3]) / float64(count) / 65535}
}

func normalizeTextureSources(doc *gltf.Document) {
	for _, texture := range doc.Textures {
		if texture.Source != nil {
			continue
		}
		extension, ok := texture.Extensions["EXT_texture_webp"]
		if !ok {
			continue
		}
		fields, err := extensionFields(extension)
		if err != nil {
			continue
		}
		source, ok := number(fields["source"])
		if ok && source >= 0 && source < len(doc.Images) {
			texture.Source = ptr(source)
		}
	}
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

func replaceFloatAccessor(doc *gltf.Document, index int, values []float32, components int, withBounds bool) error {
	if components <= 0 || len(values)%components != 0 {
		return errors.New("invalid Draco component count")
	}
	doc.Accessors[index] = newFloatAccessor(doc, values, components, withBounds)
	return nil
}

func replaceUint8Accessor(doc *gltf.Document, index int, values []uint8, components int, normalized bool) error {
	if components <= 0 || len(values)%components != 0 {
		return errors.New("invalid Draco component count")
	}
	doc.Accessors[index] = newUint8Accessor(doc, values, components, normalized)
	return nil
}

func replaceUint16Accessor(doc *gltf.Document, index int, values []uint16, components int, normalized bool) error {
	if components <= 0 || len(values)%components != 0 {
		return errors.New("invalid Draco component count")
	}
	doc.Accessors[index] = newUint16Accessor(doc, values, components, normalized)
	return nil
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

func newUint8Accessor(doc *gltf.Document, values []uint8, components int, normalized bool) *gltf.Accessor {
	b := doc.Buffers[0]
	align(b)
	offset := len(b.Data)
	b.Data = append(b.Data, values...)
	view := len(doc.BufferViews)
	doc.BufferViews = append(doc.BufferViews, &gltf.BufferView{
		Buffer: 0, ByteOffset: offset, ByteLength: len(values), ByteStride: components, Target: 34962,
	})
	b.ByteLength = len(b.Data)
	return &gltf.Accessor{
		BufferView: ptr(view), ComponentType: gltf.ComponentUbyte, Normalized: normalized,
		Count: len(values) / components, Type: accessorType(components),
	}
}

func newUint16Accessor(doc *gltf.Document, values []uint16, components int, normalized bool) *gltf.Accessor {
	b := doc.Buffers[0]
	align(b)
	offset := len(b.Data)
	for _, value := range values {
		var raw [2]byte
		binary.LittleEndian.PutUint16(raw[:], value)
		b.Data = append(b.Data, raw[:]...)
	}
	view := len(doc.BufferViews)
	doc.BufferViews = append(doc.BufferViews, &gltf.BufferView{
		Buffer: 0, ByteOffset: offset, ByteLength: len(values) * 2, ByteStride: components * 2, Target: 34962,
	})
	b.ByteLength = len(b.Data)
	return &gltf.Accessor{
		BufferView: ptr(view), ComponentType: gltf.ComponentUshort, Normalized: normalized,
		Count: len(values) / components, Type: accessorType(components),
	}
}

func align(b *gltf.Buffer) {
	for len(b.Data)%4 != 0 {
		b.Data = append(b.Data, 0)
	}
}

func number(value any) (int, bool) {
	switch n := value.(type) {
	case float64:
		return int(n), n >= 0 && n == float64(int(n))
	case int:
		return n, n >= 0
	default:
		return 0, false
	}
}

func validRange(length, offset, size int) bool {
	return offset >= 0 && size >= 0 && offset <= length && size <= length-offset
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
