package fileurl

import "testing"

func TestResolveOSSObjectKey(t *testing.T) {
	resolver := New("/static/files", "", "starweekmall-1302398453", "https://starweekmall-1302398453.cos.ap-singapore.myqcloud.com/", "")
	want := "https://starweekmall-1302398453.cos.ap-singapore.myqcloud.com/catalog/AI%20Style/Fortuny%20pleats/03/SKU_2_%E9%85%92%E7%BA%A2%E8%89%B2.jpg"
	for _, input := range []string{
		"oss://catalog/AI%20Style/Fortuny%20pleats/03/SKU_2_%E9%85%92%E7%BA%A2%E8%89%B2.jpg",
		"oss://starweekmall-1302398453/catalog/AI%20Style/Fortuny%20pleats/03/SKU_2_%E9%85%92%E7%BA%A2%E8%89%B2.jpg",
	} {
		if got := resolver.Resolve(input); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestResolveTextQuotedImagePaths(t *testing.T) {
	resolver := New("/static/files", "https://example.com/files", "", "https://example.com/oss", "https://example.com/cdn")
	input := `<img src="oss://catalog/SIZE(F).png"><img src="cdn://products/red,blue.jpg"><img src="local://products/photo with space.jpg">`
	want := `<img src="https://example.com/oss/catalog/SIZE%28F%29.png"><img src="https://example.com/cdn/products/red%2Cblue.jpg"><img src="https://example.com/files/products/photo%20with%20space.jpg">`
	if got := resolver.ResolveText(input); got != want {
		t.Fatalf("ResolveText() = %q, want %q", got, want)
	}
}
