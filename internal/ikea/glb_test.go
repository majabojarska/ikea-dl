package ikea

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestProductName(t *testing.T) {
	name, err := productName("https://www.ikea.com/pl/pl/p/mittzon-biurko-z-regulacja-wysokosci-elektryczny-bialy-s99527569/#content")
	if err != nil {
		t.Fatal(err)
	}
	if name != "mittzon-biurko-z-regulacja-wysokosci-elektryczny-bialy" {
		t.Fatalf("unexpected name: %q", name)
	}
}

func TestProductVariant(t *testing.T) {
	body := []byte(`<meta property="og:title" content="MITTZON biurko z regulacją wysokości, elektryczny biały, 120x80 cm - IKEA">`)
	if variant := productVariant(body); variant != "120x80-cm" {
		t.Fatalf("unexpected variant: %q", variant)
	}
}

func TestFetchProductAndDownloadGLB(t *testing.T) {
	const glb = "glTF\x02\x00\x00\x00"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/product":
			_, _ = w.Write([]byte(`<meta property="og:title" content="MITTZON biurko, 120x80 cm - IKEA">` +
				`{"@type":"3DModel","encoding":[{"contentUrl":"` + serverURL(r) + `/model"}]}`))
		case "/model":
			_, _ = w.Write([]byte(glb))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	product, err := FetchProduct(server.URL + "/product")
	if err != nil {
		t.Fatal(err)
	}
	if product.Name != "product" || product.Variant != "120x80-cm" {
		t.Fatalf("unexpected product metadata: %+v", product)
	}

	output := filepath.Join(t.TempDir(), "product.glb")
	if err := DownloadGLB(server.URL+"/product", output); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != glb {
		t.Fatalf("downloaded %q, want %q", data, glb)
	}
}

func TestFetchProductWithoutModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>no model</html>"))
	}))
	defer server.Close()

	if _, err := FetchProduct(server.URL); err == nil {
		t.Fatal("expected missing model error")
	}
}

func TestModelURLFromPageAcceptsArrayType(t *testing.T) {
	const modelURL = "https://web-api.ikea.com/dimma/assets/1.2/59485199/1/iqp1/glb_draco/hash-model.glb"
	body := []byte(`{"@type":["Product","3DModel"],"encoding":{"contentUrl":"` + modelURL + `"}}`)

	got, err := modelURLFromPage(body)
	if err != nil {
		t.Fatal(err)
	}
	if got != modelURL {
		t.Fatalf("model URL = %q, want %q", got, modelURL)
	}
}

func TestFetchProductHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	if _, err := FetchProduct(server.URL); err == nil {
		t.Fatal("expected HTTP error")
	}
}

func serverURL(r *http.Request) string {
	return "http://" + r.Host
}
