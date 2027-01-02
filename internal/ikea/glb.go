package ikea

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Product struct {
	ModelURL string
	Name     string
	Variant  string
}

type roteraModel struct {
	ModelURL string `json:"modelUrl"`
}

func FetchProduct(pageURL string) (Product, error) {
	body, err := fetchPage(pageURL)
	if err != nil {
		return Product{}, err
	}
	modelURL, err := modelURLFromPage(body)
	if err != nil {
		modelURL, err = modelURLFromRotera(pageURL)
		if err != nil {
			return Product{}, err
		}
	}

	name, err := productName(pageURL)
	if err != nil {
		return Product{}, err
	}
	return Product{ModelURL: modelURL, Name: name, Variant: productVariant(body)}, nil
}

func modelURLFromRotera(pageURL string) (string, error) {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return "", fmt.Errorf("parse product URL: %w", err)
	}
	match := regexp.MustCompile(`-s([0-9]{8})/?$`).FindStringSubmatch(strings.TrimRight(parsed.Path, "/"))
	if len(match) != 2 {
		return "", errors.New("product page does not contain a valid 3D model content URL")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return "", errors.New("product page does not contain a valid 3D model content URL")
	}
	endpoint := "https://web-api.ikea.com/" + parts[0] + "/" + parts[1] + "/rotera/data/model/" + match[1] + "/"
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create 3D model metadata request: %w", err)
	}
	request.Header.Set("Accept", "application/json;version=2")
	request.Header.Set("x-client-id", "4863e7d2-1428-4324-890b-ae5dede24fc6")
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("fetch 3D model metadata: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return "", errors.New("product page does not contain a valid 3D model content URL")
	}
	var model roteraModel
	if err := json.NewDecoder(resp.Body).Decode(&model); err != nil || !isHTTPURL(model.ModelURL) {
		return "", errors.New("product page does not contain a valid 3D model content URL")
	}
	return model.ModelURL, nil
}

func isHTTPURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func DownloadGLB(pageURL, output string) error {
	product, err := FetchProduct(pageURL)
	if err != nil {
		return err
	}
	resp, err := http.Get(product.ModelURL)
	if err != nil {
		return fmt.Errorf("download GLB: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("download GLB: %s", resp.Status)
	}
	file, err := os.CreateTemp(filepath.Dir(output), ".ikea-dl-*.glb")
	if err != nil {
		return fmt.Errorf("create %s: %w", output, err)
	}
	tempPath := file.Name()
	defer func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}()
	if _, err := io.Copy(file, resp.Body); err != nil {
		return fmt.Errorf("write %s: %w", output, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", output, err)
	}
	if err := os.Rename(tempPath, output); err != nil {
		return fmt.Errorf("replace %s: %w", output, err)
	}
	return nil
}

func fetchPage(pageURL string) ([]byte, error) {
	resp, err := http.Get(pageURL)
	if err != nil {
		return nil, fmt.Errorf("fetch product page: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("fetch product page: %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read product page: %w", err)
	}
	return body, nil
}

func modelURLFromPage(body []byte) (string, error) {
	for index, char := range body {
		if char != '{' && char != '[' {
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(body[index:]))
		var value any
		if err := decoder.Decode(&value); err == nil {
			if modelURL, ok := findModelURL(value); ok {
				return modelURL, nil
			}
		}
	}
	return "", errors.New("product page does not contain a valid 3D model content URL")
}

func findModelURL(value any) (string, bool) {
	switch value := value.(type) {
	case map[string]any:
		if is3DModelType(value["@type"]) {
			if modelURL, ok := findContentURL(value["contentUrl"]); ok {
				return modelURL, true
			}
			if modelURL, ok := findContentURL(value["encoding"]); ok {
				return modelURL, true
			}
		}
		for _, child := range value {
			if modelURL, ok := findModelURL(child); ok {
				return modelURL, true
			}
		}
	case []any:
		for _, child := range value {
			if modelURL, ok := findModelURL(child); ok {
				return modelURL, true
			}
		}
	}
	return "", false
}

func is3DModelType(value any) bool {
	switch value := value.(type) {
	case string:
		return value == "3DModel"
	case []any:
		for _, item := range value {
			if is3DModelType(item) {
				return true
			}
		}
	}
	return false
}

func findContentURL(value any) (string, bool) {
	switch value := value.(type) {
	case string:
		if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			return value, true
		}
	case map[string]any:
		return findContentURL(value["contentUrl"])
	case []any:
		for _, child := range value {
			if modelURL, ok := findContentURL(child); ok {
				return modelURL, true
			}
		}
	}
	return "", false
}

func productName(pageURL string) (string, error) {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return "", fmt.Errorf("parse product URL: %w", err)
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 0 {
		return "", errors.New("product URL does not contain a product name")
	}
	slug := parts[len(parts)-1]
	slug = regexp.MustCompile(`-s[0-9]+$`).ReplaceAllString(slug, "")
	if slug == "" {
		return "", errors.New("product URL does not contain a product name")
	}
	return slug, nil
}

func productVariant(body []byte) string {
	title := string(body)
	if start := strings.Index(title, `"og:title" content="`); start >= 0 {
		title = title[start+len(`"og:title" content="`):]
		if end := strings.IndexByte(title, '"'); end >= 0 {
			title = title[:end]
		}
	}
	variant := regexp.MustCompile(`\b[0-9]+(?:[,.][0-9]+)?\s*x\s*[0-9]+(?:[,.][0-9]+)?\s*cm\b`).FindString(title)
	fields := strings.Fields(variant)
	if len(fields) < 2 {
		return ""
	}
	return strings.Join(fields[:len(fields)-1], "") + "-" + fields[len(fields)-1]
}
