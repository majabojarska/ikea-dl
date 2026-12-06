package ikea

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

type Product struct {
	ModelURL string
	Name     string
	Variant  string
}

func FetchProduct(pageURL string) (Product, error) {
	body, err := fetchPage(pageURL)
	if err != nil {
		return Product{}, err
	}
	modelURL, err := modelURLFromPage(body)
	if err != nil {
		return Product{}, err
	}
	name, err := productName(pageURL)
	if err != nil {
		return Product{}, err
	}
	return Product{ModelURL: modelURL, Name: name, Variant: productVariant(body)}, nil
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
	file, err := os.Create(output)
	if err != nil {
		return fmt.Errorf("create %s: %w", output, err)
	}
	defer func() { _ = file.Close() }()
	if _, err := io.Copy(file, resp.Body); err != nil {
		return fmt.Errorf("write %s: %w", output, err)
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
	section := string(body)
	start := strings.Index(section, `"@type":"3DModel"`)
	if start < 0 {
		return "", errors.New("product page does not contain a 3D model")
	}
	section = section[start:]
	const key = `"contentUrl":"`
	i := strings.Index(section, key)
	if i < 0 {
		return "", errors.New("3D model does not contain a content URL")
	}
	section = section[i+len(key):]
	j := strings.IndexByte(section, '"')
	if j < 0 {
		return "", errors.New("invalid 3D model content URL")
	}
	modelURL, err := url.PathUnescape(strings.ReplaceAll(section[:j], `\/`, `/`))
	if err != nil {
		return "", fmt.Errorf("decode model URL: %w", err)
	}
	return modelURL, nil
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
