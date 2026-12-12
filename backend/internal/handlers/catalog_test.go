package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestCatalogLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:catalog-handler?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.CatalogCategory{}, &models.CatalogCategoryTranslation{}, &models.CatalogProduct{}, &models.CatalogProductTranslation{}, &models.CatalogProductImage{}, &models.CatalogProductImageTranslation{}, &models.CatalogAttribute{}, &models.CatalogAttributeTranslation{}, &models.CatalogAttributeValue{}, &models.CatalogAttributeValueTranslation{}, &models.CatalogProductAttributeValue{}); err != nil {
		t.Fatal(err)
	}
	h := CatalogHandler{DB: db}
	r := gin.New()
	r.POST("/api/catalog/categories", h.SaveCategory)
	r.GET("/api/catalog/categories", h.Categories)
	r.PUT("/api/catalog/categories/:id", h.SaveCategory)
	r.PATCH("/api/catalog/categories/:id/list-field", h.UpdateCategoryListField)
	r.DELETE("/api/catalog/categories/:id", h.DeleteCategory)
	r.POST("/api/catalog/products", h.SaveProduct)
	r.GET("/api/catalog/products", h.Products)
	r.PUT("/api/catalog/products/:id", h.SaveProduct)
	r.PATCH("/api/catalog/products/:id/list-field", h.UpdateProductListField)
	r.GET("/api/public/catalog/products", h.Products)
	r.POST("/api/catalog/attributes", h.SaveAttribute)
	r.GET("/api/catalog/attributes", h.Attributes)
	r.PUT("/api/catalog/attributes/:id", h.SaveAttribute)
	r.PATCH("/api/catalog/attributes/:id/list-field", h.UpdateAttributeListField)
	request := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		return out
	}
	category := request(http.MethodPost, "/api/catalog/categories", map[string]any{"slug": "fabric", "translations": []any{map[string]any{"locale": "en", "name": "Fabric"}}})
	if category.Code != 201 {
		t.Fatalf("category: %d %s", category.Code, category.Body.String())
	}
	child := request(http.MethodPost, "/api/catalog/categories", map[string]any{"slug": "natural-fabric", "parent_id": 1, "translations": []any{map[string]any{"locale": "en", "name": "Natural fabric"}}})
	if child.Code != 201 {
		t.Fatalf("child category: %d %s", child.Code, child.Body.String())
	}
	cycle := request(http.MethodPut, "/api/catalog/categories/1", map[string]any{"slug": "fabric", "parent_id": 2, "translations": []any{map[string]any{"locale": "en", "name": "Fabric"}}})
	if cycle.Code != 400 {
		t.Fatalf("category cycle should be rejected: %d %s", cycle.Code, cycle.Body.String())
	}
	attribute := map[string]any{"code": "material", "translations": []any{map[string]any{"locale": "en", "name": "Material"}}, "values": []any{map[string]any{"code": "cotton", "translations": []any{map[string]any{"locale": "en", "label": "Cotton"}}}}}
	if result := request(http.MethodPost, "/api/catalog/attributes", attribute); result.Code != 201 {
		t.Fatalf("attribute: %d %s", result.Code, result.Body.String())
	}
	product := map[string]any{"category_id": 1, "slug": "cotton-fabric", "sku": "CF-001", "unit_price": 2.5, "status": "active", "translations": []any{map[string]any{"locale": "en", "name": "Cotton fabric", "summary": "Cotton fabric for trade buyers.", "description": "<p><strong>Cotton</strong><img src=\"local://catalog/cotton.webp\"></p><script>alert(1)</script>"}}, "images": []any{map[string]any{"url": "local://catalog/cotton.webp", "translations": []any{map[string]any{"locale": "en", "alt": "Cotton fabric"}}}}, "attribute_values": []any{map[string]any{"attribute_id": 1, "value_id": 1}}}
	created := request(http.MethodPost, "/api/catalog/products", product)
	if created.Code != 201 {
		t.Fatalf("product: %d %s", created.Code, created.Body.String())
	}
	draft := map[string]any{"category_id": 2, "slug": "linen-fabric", "sku": "LF-002", "status": "draft", "translations": []any{map[string]any{"locale": "en", "name": "Linen fabric"}}}
	if result := request(http.MethodPost, "/api/catalog/products", draft); result.Code != 201 {
		t.Fatalf("draft product: %d %s", result.Code, result.Body.String())
	}
	var adminProducts struct {
		Data struct {
			List []models.CatalogProduct `json:"list"`
		} `json:"data"`
	}
	adminList := request(http.MethodGet, "/api/catalog/products", nil)
	if err := json.Unmarshal(adminList.Body.Bytes(), &adminProducts); err != nil || len(adminProducts.Data.List) != 2 || adminProducts.Data.List[0].ID != 2 {
		t.Fatalf("newest product should be first: %d %s %v", adminList.Code, adminList.Body.String(), err)
	}
	filtered := request(http.MethodGet, "/api/catalog/products?q=cotton&status=active&sort_by=name&sort_order=asc", nil)
	if err := json.Unmarshal(filtered.Body.Bytes(), &adminProducts); err != nil || len(adminProducts.Data.List) != 1 || adminProducts.Data.List[0].ID != 1 {
		t.Fatalf("product filter: %d %s %v", filtered.Code, filtered.Body.String(), err)
	}
	if result := request(http.MethodPatch, "/api/catalog/products/2/list-field", map[string]any{"status": "active"}); result.Code != 400 {
		t.Fatalf("draft without image should not publish: %d %s", result.Code, result.Body.String())
	}
	if result := request(http.MethodPatch, "/api/catalog/products/1/list-field", map[string]any{"sort_order": 7}); result.Code != 200 {
		t.Fatalf("product inline sort: %d %s", result.Code, result.Body.String())
	}
	var sorted models.CatalogProduct
	if err := db.First(&sorted, 1).Error; err != nil || sorted.SortOrder != 7 || sorted.Status != "active" {
		t.Fatalf("inline sort changed other fields: %v %+v", err, sorted)
	}
	categoryList := request(http.MethodGet, "/api/catalog/categories?q=natural&sort_by=name&sort_order=asc", nil)
	if categoryList.Code != 200 || !bytes.Contains(categoryList.Body.Bytes(), []byte("natural-fabric")) || bytes.Contains(categoryList.Body.Bytes(), []byte("\"slug\":\"fabric\"")) {
		t.Fatalf("category filter: %d %s", categoryList.Code, categoryList.Body.String())
	}
	attributeList := request(http.MethodGet, "/api/catalog/attributes?q=material&sort_by=value_count&sort_order=desc", nil)
	if attributeList.Code != 200 || !bytes.Contains(attributeList.Body.Bytes(), []byte("material")) {
		t.Fatalf("attribute filter: %d %s", attributeList.Code, attributeList.Body.String())
	}
	for path, keys := range map[string][]string{
		"/api/catalog/categories": {"id", "image", "name", "slug", "parent", "pinned", "sort_order", "status"},
		"/api/catalog/products":   {"id", "image", "name", "sku", "category", "moq", "unit_price", "pinned", "sort_order", "status"},
		"/api/catalog/attributes": {"id", "name", "code", "value_count", "sort_order", "status"},
	} {
		for _, key := range keys {
			result := request(http.MethodGet, path+"?sort_by="+key+"&sort_order=asc", nil)
			if result.Code != 200 {
				t.Fatalf("%s sort %s: %d %s", path, key, result.Code, result.Body.String())
			}
		}
	}
	if result := request(http.MethodPatch, "/api/catalog/categories/2/list-field", map[string]any{"status": "disabled"}); result.Code != 200 {
		t.Fatalf("category inline status: %d %s", result.Code, result.Body.String())
	}
	if result := request(http.MethodPatch, "/api/catalog/attributes/1/list-field", map[string]any{"status": "disabled"}); result.Code != 200 {
		t.Fatalf("attribute inline status: %d %s", result.Code, result.Body.String())
	}
	var savedCategory models.CatalogCategory
	var savedAttribute models.CatalogAttribute
	if err := db.First(&savedCategory, 2).Error; err != nil || savedCategory.Status != "disabled" {
		t.Fatalf("category status not updated: %v %+v", err, savedCategory)
	}
	if err := db.First(&savedAttribute, 1).Error; err != nil || savedAttribute.Status != "disabled" {
		t.Fatalf("attribute status not updated: %v %+v", err, savedAttribute)
	}
	listed := request(http.MethodGet, "/api/public/catalog/products", nil)
	if listed.Code != 200 || !bytes.Contains(listed.Body.Bytes(), []byte("Cotton fabric")) {
		t.Fatalf("public list: %d %s", listed.Code, listed.Body.String())
	}
	var publicProducts struct {
		Data struct {
			List []models.CatalogProduct `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &publicProducts); err != nil || len(publicProducts.Data.List) != 1 {
		t.Fatalf("public products: %v %s", err, listed.Body.String())
	}
	publicDescription := publicProducts.Data.List[0].Translations[0].Description
	if !strings.Contains(publicDescription, "<strong>Cotton</strong>") || !strings.Contains(publicDescription, "/static/files/catalog/cotton.webp") || strings.Contains(publicDescription, "<script") {
		t.Fatalf("public description should preserve safe rich text: %s", publicDescription)
	}
	var first models.CatalogProduct
	if err := db.First(&first, 1).Error; err != nil || first.PrimaryImageID == nil {
		t.Fatalf("primary image not saved: %v %+v", err, first)
	}
	attribute["values"] = []any{map[string]any{"id": 1, "code": "cotton", "translations": []any{map[string]any{"locale": "en", "label": "Pure cotton"}}}}
	if result := request(http.MethodPut, "/api/catalog/attributes/1", attribute); result.Code != 200 {
		t.Fatalf("attribute edit: %d %s", result.Code, result.Body.String())
	}
	product["unit_price"] = nil
	updated := request(http.MethodPut, "/api/catalog/products/1", product)
	if updated.Code != 200 {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	var saved models.CatalogProduct
	if err := db.First(&saved, 1).Error; err != nil || saved.UnitPrice != nil {
		t.Fatalf("nullable price was not saved: %v %+v", err, saved)
	}
	for _, tc := range []struct {
		path  string
		total int64
	}{
		{"categories", 2}, {"products", 2}, {"attributes", 1},
	} {
		out := request(http.MethodGet, "/api/catalog/"+tc.path+"?page=1&size=1", nil)
		var response struct {
			Data struct {
				List  []json.RawMessage `json:"list"`
				Total int64             `json:"total"`
				Page  int               `json:"page"`
				Size  int               `json:"size"`
			} `json:"data"`
		}
		if err := json.Unmarshal(out.Body.Bytes(), &response); err != nil || out.Code != 200 || len(response.Data.List) != 1 || response.Data.Total != tc.total || response.Data.Page != 1 || response.Data.Size != 1 {
			t.Fatalf("%s first page: %d %s %v", tc.path, out.Code, out.Body.String(), err)
		}
	}
	secondPage := request(http.MethodGet, "/api/catalog/products?page=2&size=1&sort_by=id&sort_order=desc", nil)
	var second struct {
		Data struct {
			List []models.CatalogProduct `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(secondPage.Body.Bytes(), &second); err != nil || len(second.Data.List) != 1 || second.Data.List[0].ID != 1 {
		t.Fatalf("product second page: %d %s %v", secondPage.Code, secondPage.Body.String(), err)
	}
	filteredPage := request(http.MethodGet, "/api/catalog/categories?page=1&size=1&q=natural", nil)
	var filteredCount struct {
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(filteredPage.Body.Bytes(), &filteredCount); err != nil || filteredCount.Data.Total != 1 {
		t.Fatalf("filtered category total: %d %s %v", filteredPage.Code, filteredPage.Body.String(), err)
	}
	blocked := request(http.MethodDelete, "/api/catalog/categories/1", nil)
	if blocked.Code != 400 {
		t.Fatalf("category deletion should be blocked: %d", blocked.Code)
	}
	for _, scoped := range []struct {
		categoryID int
		valueCode  string
	}{
		{1, "cotton"}, {2, "linen"},
	} {
		body := map[string]any{"category_id": scoped.categoryID, "code": "composition", "translations": []any{map[string]any{"locale": "en", "name": "Composition"}}, "values": []any{map[string]any{"code": scoped.valueCode, "translations": []any{map[string]any{"locale": "en", "label": scoped.valueCode}}}}}
		if result := request(http.MethodPost, "/api/catalog/attributes", body); result.Code != 201 {
			t.Fatalf("category-specific attribute: %d %s", result.Code, result.Body.String())
		}
	}
	var firstScoped, secondScoped models.CatalogAttribute
	if err := db.Preload("Values").Where("code = ? AND category_id = ?", "composition", 1).First(&firstScoped).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Preload("Values").Where("code = ? AND category_id = ?", "composition", 2).First(&secondScoped).Error; err != nil {
		t.Fatal(err)
	}
	if len(firstScoped.Values) != 1 || len(secondScoped.Values) != 1 || firstScoped.Values[0].Code == secondScoped.Values[0].Code {
		t.Fatalf("categories should have independent values: %+v %+v", firstScoped.Values, secondScoped.Values)
	}
	if result := request(http.MethodGet, "/api/catalog/attributes?category_id=2", nil); result.Code != 200 || !bytes.Contains(result.Body.Bytes(), []byte("linen")) || bytes.Contains(result.Body.Bytes(), []byte("cotton")) {
		t.Fatalf("category attribute filter: %d %s", result.Code, result.Body.String())
	}
	newProduct := map[string]any{"category_id": 1, "slug": "scoped-attribute-test", "sku": "SCOPE-001", "status": "draft", "translations": []any{map[string]any{"locale": "en", "name": "Scoped attribute test"}}, "attribute_values": []any{map[string]any{"attribute_id": secondScoped.ID, "value_id": secondScoped.Values[0].ID}}}
	if result := request(http.MethodPost, "/api/catalog/products", newProduct); result.Code != 400 {
		t.Fatalf("attribute from another category should be rejected: %d %s", result.Code, result.Body.String())
	}
	newProduct["attribute_values"] = []any{map[string]any{"attribute_id": firstScoped.ID, "value_id": firstScoped.Values[0].ID}}
	if result := request(http.MethodPost, "/api/catalog/products", newProduct); result.Code != 201 {
		t.Fatalf("attribute from product category should be accepted: %d %s", result.Code, result.Body.String())
	}
}

func TestCategoryListFiltersAndSortsVisibleNames(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:category-list?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.CatalogCategory{}, &models.CatalogCategoryTranslation{}); err != nil {
		t.Fatal(err)
	}
	parent := models.CatalogCategory{Slug: "category", Status: "active", Translations: []models.CatalogCategoryTranslation{{Locale: "en", Name: "测试类目"}}}
	if err := db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	child := models.CatalogCategory{Slug: "attribute", ParentID: &parent.ID, Status: "active", Translations: []models.CatalogCategoryTranslation{{Locale: "en", Name: "测试参数"}}}
	if err := db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.GET("/api/catalog/categories", (CatalogHandler{DB: db}).Categories)
	request := func(query string) []models.CatalogCategory {
		t.Helper()
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/catalog/categories?"+query, nil))
		if out.Code != http.StatusOK {
			t.Fatalf("category list %s: %d %s", query, out.Code, out.Body.String())
		}
		var response struct {
			Data struct {
				List []models.CatalogCategory `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(out.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Data.List
	}
	filtered := request("q=%E6%B5%8B%E8%AF%95%E7%B1%BB%E7%9B%AE")
	if len(filtered) != 1 || filtered[0].ID != parent.ID {
		t.Fatalf("visible name filter should return only parent: %+v", filtered)
	}
	pagedFiltered := request("sort_by=image&sort_order=desc&page=1&size=10&q=%E6%B5%8B%E8%AF%95%E7%B1%BB%E7%9B%AE")
	if len(pagedFiltered) != 1 || pagedFiltered[0].ID != parent.ID {
		t.Fatalf("paged visible name filter should return only parent: %+v", pagedFiltered)
	}
	ascending := request("sort_by=parent&sort_order=asc")
	descending := request("sort_by=parent&sort_order=desc")
	if len(ascending) != 2 || len(descending) != 2 || ascending[0].ID == descending[0].ID {
		t.Fatalf("parent sort should change row order: asc=%+v desc=%+v", ascending, descending)
	}
}
