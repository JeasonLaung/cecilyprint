package handlers

import (
	"bytes"
	"github.com/gin-gonic/gin"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func TestInquiryImageLimits(t *testing.T) {
	makeFile := func(name string, data []byte) *multipart.FileHeader {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		p, _ := w.CreateFormFile("images", name)
		p.Write(data)
		w.Close()
		r := httptest.NewRequest("POST", "/", &b)
		r.Header.Set("Content-Type", w.FormDataContentType())
		if e := r.ParseMultipartForm(3 << 20); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { r.MultipartForm.RemoveAll() })
		return r.MultipartForm.File["images"][0]
	}
	png := append([]byte{137, 80, 78, 71, 13, 10, 26, 10}, make([]byte, 64)...)
	good := makeFile("reference.png", png)
	if e := validateInquiryImages([]*multipart.FileHeader{good, good, good}); e != nil {
		t.Fatal(e)
	}
	for _, files := range [][]*multipart.FileHeader{{good, good, good, good}, {makeFile("fake.jpg", []byte("not an image"))}, {makeFile("vector.svg", []byte("<svg/>"))}, {makeFile("big.png", append(png, make([]byte, 2<<20)...))}} {
		if validateInquiryImages(files) == nil {
			t.Fatal("accepted invalid attachments")
		}
	}
}

func TestInquiryMultipartRejectsUnsupportedImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	writer.WriteField("payload", `{"name":"Test","email":"test@example.com","message":"Reference"}`)
	part, _ := writer.CreateFormFile("images", "fake.png")
	part.Write([]byte("not an image"))
	writer.Close()
	request := httptest.NewRequest("POST", "/", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	router := gin.New()
	handler := &InquiryHandler{}
	router.POST("/", handler.CreatePublic)
	router.ServeHTTP(response, request)
	if response.Code != 400 {
		t.Fatalf("expected 400, got %d: %s", response.Code, response.Body.String())
	}
}
