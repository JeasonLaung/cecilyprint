package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
)

func TestFormCaptchaIsSingleUseAndExpires(t *testing.T) {
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	handler := &FormCaptchaHandler{Redis: client}
	ctx := context.Background()
	id := "12345678-1234-1234-1234-123456789abc"
	key := "form-captcha:" + id
	if err := saveCaptcha.Run(ctx, client, []string{key}, "123456", formCaptchaTTL.Milliseconds()).Err(); err != nil {
		t.Fatal(err)
	}
	if ok, err := handler.Verify(ctx, id, "000000"); err != nil || ok {
		t.Fatalf("wrong answer accepted or errored: ok=%v err=%v", ok, err)
	}
	if ok, err := handler.Verify(ctx, id, "123456"); err != nil || !ok {
		t.Fatalf("correct answer rejected: ok=%v err=%v", ok, err)
	}
	if ok, err := handler.Verify(ctx, id, "123456"); err != nil || ok {
		t.Fatalf("replayed answer accepted or errored: ok=%v err=%v", ok, err)
	}
	if err := saveCaptcha.Run(ctx, client, []string{key}, "654321", formCaptchaTTL.Milliseconds()).Err(); err != nil {
		t.Fatal(err)
	}
	server.FastForward(2*time.Minute + time.Second)
	if ok, err := handler.Verify(ctx, id, "654321"); err != nil || ok {
		t.Fatalf("expired answer accepted or errored: ok=%v err=%v", ok, err)
	}
}

func TestFormCaptchaRejectsAfterThreeAttempts(t *testing.T) {
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()
	handler := &FormCaptchaHandler{Redis: client}
	ctx := context.Background()
	id := "12345678-1234-1234-1234-123456789abc"
	if err := saveCaptcha.Run(ctx, client, []string{"form-captcha:" + id}, "123456", formCaptchaTTL.Milliseconds()).Err(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if ok, err := handler.Verify(ctx, id, "000000"); err != nil || ok {
			t.Fatalf("wrong attempt %d accepted or errored: ok=%v err=%v", i+1, ok, err)
		}
	}
	if ok, err := handler.Verify(ctx, id, "123456"); err != nil || ok {
		t.Fatalf("answer accepted after challenge was exhausted: ok=%v err=%v", ok, err)
	}
}

func TestRecaptchaChecksHostnameActionAndScore(t *testing.T) {
	base := recaptchaVerification{Success: true, Hostname: "shop.example.com", Action: "inquiry", Score: 0.8}
	settings := captchaSettings{Mode: "recaptcha_v3", V3Threshold: 0.5}
	for _, test := range []struct {
		name           string
		response       recaptchaVerification
		action, origin string
		want           bool
	}{
		{"valid v3", base, "inquiry", "https://shop.example.com/contact", true},
		{"wrong action", base, "login", "https://shop.example.com/contact", false},
		{"wrong hostname", base, "inquiry", "https://other.example.com/contact", false},
		{"missing origin", base, "inquiry", "", false},
		{"low score", recaptchaVerification{Success: true, Hostname: "shop.example.com", Action: "inquiry", Score: 0.4}, "inquiry", "https://shop.example.com/contact", false},
		{"google failure", recaptchaVerification{Hostname: "shop.example.com", Action: "inquiry", Score: 0.8}, "inquiry", "https://shop.example.com/contact", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := validRecaptchaResult(test.response, settings, test.action, test.origin); got != test.want {
				t.Fatalf("validRecaptchaResult() = %v, want %v", got, test.want)
			}
		})
	}
	if !validRecaptchaResult(recaptchaVerification{Success: true, Hostname: "shop.example.com"}, captchaSettings{Mode: "recaptcha_v2"}, "inquiry", "https://shop.example.com/contact") {
		t.Fatal("valid v2 response rejected")
	}
}
