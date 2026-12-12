package priceupdates

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

const (
	priceEmailTemplateGroup     = "price_updates"
	currentEmailTemplateVersion = "2026-10-03-subscription-success-v1"
)

var ErrInvalidEmailTemplates = errors.New("invalid email templates")

// EmailTemplates configures the two subscription email types managed from the
// subscribers page. An empty FromName falls back to the global email setting.
type EmailTemplates struct {
	FromName            string `json:"from_name"`
	ConfirmationSubject string `json:"confirmation_subject"`
	ConfirmationBody    string `json:"confirmation_body"`
	DigestSubject       string `json:"digest_subject"`
	DigestBody          string `json:"digest_body"`
}

func defaultEmailTemplates() EmailTemplates {
	return EmailTemplates{
		ConfirmationSubject: "You’re subscribed to Starpleats updates",
		ConfirmationBody: `<div style="display:none;max-height:0;overflow:hidden;opacity:0">Your Starpleats subscription is active.</div>` +
			`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width:100%;background:#f3f5f9;font-family:Arial,Helvetica,sans-serif;color:#111827"><tr><td align="center" style="padding:32px 12px">` +
			`<table role="presentation" width="640" cellpadding="0" cellspacing="0" style="width:100%;max-width:640px;background:#ffffff;border:1px solid #e5e7eb;border-radius:16px;overflow:hidden">` +
			`<tr><td style="padding:24px 32px;border-bottom:4px solid #4f6edb"><a href="{{site_url}}/en/" style="text-decoration:none;color:#111827"><img src="{{site_url}}/images/brand-logo.webp" width="42" height="42" alt="Starpleats" style="display:inline-block;vertical-align:middle;border:0"><span style="display:inline-block;vertical-align:middle;margin-left:10px;font-size:22px;font-weight:700;letter-spacing:-0.4px">Starpleats</span></a></td></tr>` +
			`<tr><td style="padding:40px 32px 32px"><p style="margin:0 0 12px;color:#4f6edb;font-size:12px;font-weight:700;letter-spacing:1.2px">B2B EMAIL UPDATES</p><h1 style="margin:0 0 18px;color:#111827;font-size:30px;line-height:1.2;letter-spacing:-0.7px">Your subscription is active</h1>` +
			`<p style="margin:0 0 24px;color:#4b5563;font-size:16px;line-height:1.65">Thank you for subscribing to Starpleats updates. You’ll receive the product availability, pricing and market communications you selected.</p>` +
			`<table role="presentation" cellpadding="0" cellspacing="0"><tr><td bgcolor="#4f6edb" style="border-radius:8px"><a href="{{settings_url}}" style="display:inline-block;padding:14px 24px;color:#ffffff;font-size:16px;font-weight:700;text-decoration:none">Manage email preferences</a></td></tr></table></td></tr>` +
			`<tr><td style="padding:22px 32px;background:#f8fafc;border-top:1px solid #e5e7eb;color:#6b7280;font-size:12px;line-height:1.6">Starpleats · Wholesale supply<br><a href="{{unsubscribe_url}}" style="color:#4f6edb;text-decoration:underline">Unsubscribe</a><span style="color:#cbd5e1"> &nbsp;·&nbsp; </span><a href="{{settings_url}}" style="color:#4f6edb;text-decoration:underline">Email settings</a></td></tr>` +
			`</table></td></tr></table>`,
		DigestSubject: "Starpleats wholesale price update",
		DigestBody: `<div style="display:none;max-height:0;overflow:hidden;opacity:0">The latest Starpleats wholesale product and pricing update.</div>` +
			`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width:100%;background:#f3f5f9;font-family:Arial,Helvetica,sans-serif;color:#111827"><tr><td align="center" style="padding:32px 12px">` +
			`<table role="presentation" width="760" cellpadding="0" cellspacing="0" style="width:100%;max-width:760px;background:#ffffff;border:1px solid #e5e7eb;border-radius:16px;overflow:hidden">` +
			`<tr><td style="padding:24px 32px;border-bottom:4px solid #4f6edb"><a href="{{site_url}}/en/" style="text-decoration:none;color:#111827"><img src="{{site_url}}/images/brand-logo.webp" width="42" height="42" alt="Starpleats" style="display:inline-block;vertical-align:middle;border:0"><span style="display:inline-block;vertical-align:middle;margin-left:10px;font-size:22px;font-weight:700;letter-spacing:-0.4px">Starpleats</span></a></td></tr>` +
			`<tr><td style="padding:40px 32px 18px"><p style="margin:0 0 12px;color:#4f6edb;font-size:12px;font-weight:700;letter-spacing:1.2px">WHOLESALE PRICE UPDATE</p><h1 style="margin:0 0 16px;color:#111827;font-size:30px;line-height:1.2;letter-spacing:-0.7px">Current wholesale products and pricing</h1>` +
			`<p style="margin:0;color:#4b5563;font-size:16px;line-height:1.65">Review current wholesale offers prepared for trade buyers across Europe.</p></td></tr>` +
			`<tr><td style="padding:12px 32px 28px;overflow-x:auto">{{quote_title}}{{price_table}}</td></tr>` +
			`<tr><td style="padding:0 32px 36px"><p style="margin:0 0 22px;padding:14px 16px;background:#f8fafc;border-left:4px solid #4f6edb;color:#64748b;font-size:13px;line-height:1.6">Availability and final pricing depend on product specifications, quantity and the confirmed offer.</p>` +
			`<table role="presentation" cellpadding="0" cellspacing="0"><tr><td bgcolor="#4f6edb" style="border-radius:8px"><a href="{{site_url}}/en/product/" style="display:inline-block;padding:13px 22px;color:#ffffff;font-size:15px;font-weight:700;text-decoration:none">View wholesale stock</a></td></tr></table></td></tr>` +
			`<tr><td style="padding:22px 32px;background:#f8fafc;border-top:1px solid #e5e7eb;color:#6b7280;font-size:12px;line-height:1.6">Starpleats · Wholesale supply<br><a href="{{unsubscribe_url}}" style="color:#4f6edb;text-decoration:underline">Unsubscribe</a><span style="color:#cbd5e1"> &nbsp;·&nbsp; </span><a href="{{settings_url}}" style="color:#4f6edb;text-decoration:underline">Email settings</a></td></tr>` +
			`</table></td></tr></table>`,
	}
}

// EmailTemplateSettings returns editable defaults when no custom template has
// been saved yet.
func (s *Service) EmailTemplateSettings(ctx context.Context) (EmailTemplates, error) {
	templates, _, err := s.loadEmailTemplates(ctx)
	return templates, err
}

func (s *Service) loadEmailTemplates(ctx context.Context) (EmailTemplates, bool, error) {
	templates := defaultEmailTemplates()
	var rows []models.SEOSetting
	if err := s.DB.WithContext(ctx).Where("group_name = ?", priceEmailTemplateGroup).Find(&rows).Error; err != nil {
		return EmailTemplates{}, false, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	assignGeneric := func(key string, target *string) {
		if value, ok := values[key]; ok && !strings.Contains(strings.ToLower(value), "iphone") {
			*target = value
		}
	}
	// When upgrading from the branded confirmation email, retain unrelated
	// sender and digest customisations while replacing the obsolete confirmation
	// content with the subscription-success template.
	if values["price_updates.template_version"] != currentEmailTemplateVersion {
		if values["price_updates.template_version"] == "2026-09-18-brand-v1" {
			assignGeneric("price_updates.email_from_name", &templates.FromName)
			assignGeneric("price_updates.digest_subject", &templates.DigestSubject)
			assignGeneric("price_updates.digest_body", &templates.DigestBody)
			templates.DigestBody = ensureQuoteTitlePlaceholder(templates.DigestBody)
		}
		return templates, false, nil
	}
	assignGeneric("price_updates.email_from_name", &templates.FromName)
	assignGeneric("price_updates.confirmation_subject", &templates.ConfirmationSubject)
	assignGeneric("price_updates.confirmation_body", &templates.ConfirmationBody)
	assignGeneric("price_updates.digest_subject", &templates.DigestSubject)
	assignGeneric("price_updates.digest_body", &templates.DigestBody)
	templates.DigestBody = ensureQuoteTitlePlaceholder(templates.DigestBody)
	return templates, len(rows) > 0, nil
}

func ensureQuoteTitlePlaceholder(body string) string {
	if strings.Contains(body, "{{quote_title}}") {
		return body
	}
	if strings.Contains(body, "{{price_table}}") {
		return strings.Replace(body, "{{price_table}}", "{{quote_title}}{{price_table}}", 1)
	}
	return body + "{{quote_title}}"
}

func (s *Service) SaveEmailTemplateSettings(ctx context.Context, templates EmailTemplates) (EmailTemplates, error) {
	templates.FromName = strings.TrimSpace(templates.FromName)
	templates.ConfirmationSubject = strings.TrimSpace(templates.ConfirmationSubject)
	templates.DigestSubject = strings.TrimSpace(templates.DigestSubject)
	if templates.ConfirmationSubject == "" || templates.DigestSubject == "" || strings.TrimSpace(templates.ConfirmationBody) == "" || strings.TrimSpace(templates.DigestBody) == "" {
		return EmailTemplates{}, fmt.Errorf("%w: 邮件主题和正文不能为空", ErrInvalidEmailTemplates)
	}
	if utf8.RuneCountInString(templates.FromName) > 120 {
		return EmailTemplates{}, fmt.Errorf("%w: 发件人名称不能超过 120 个字符", ErrInvalidEmailTemplates)
	}
	if utf8.RuneCountInString(templates.ConfirmationSubject) > 255 || utf8.RuneCountInString(templates.DigestSubject) > 255 {
		return EmailTemplates{}, fmt.Errorf("%w: 邮件主题不能超过 255 个字符", ErrInvalidEmailTemplates)
	}
	if len(templates.ConfirmationBody) > 1<<20 || len(templates.DigestBody) > 1<<20 {
		return EmailTemplates{}, fmt.Errorf("%w: 邮件正文不能超过 1MB", ErrInvalidEmailTemplates)
	}

	values := map[string]string{
		"price_updates.template_version":     currentEmailTemplateVersion,
		"price_updates.email_from_name":      templates.FromName,
		"price_updates.confirmation_subject": templates.ConfirmationSubject,
		"price_updates.confirmation_body":    templates.ConfirmationBody,
		"price_updates.digest_subject":       templates.DigestSubject,
		"price_updates.digest_body":          templates.DigestBody,
	}
	if err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if err := upsertTemplateSetting(tx, key, value); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return EmailTemplates{}, err
	}
	return s.EmailTemplateSettings(ctx)
}

func upsertTemplateSetting(tx *gorm.DB, key, value string) error {
	var setting models.SEOSetting
	result := tx.Unscoped().Where("`key` = ?", key).First(&setting)
	if result.Error != nil && !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return tx.Create(&models.SEOSetting{Key: key, Value: value, Group: priceEmailTemplateGroup}).Error
	}
	return tx.Unscoped().Model(&setting).Updates(map[string]interface{}{
		"value": value, "encrypted": "", "is_secret": false,
		"group_name": priceEmailTemplateGroup, "deleted_at": nil,
	}).Error
}

func (s *Service) subscriptionSuccessMessage(ctx context.Context, locale, siteURL string) (subject, body, fromName string, err error) {
	templates, _, err := s.loadEmailTemplates(ctx)
	if err != nil {
		return "", "", "", err
	}
	_ = locale
	body = templates.ConfirmationBody
	body = strings.ReplaceAll(body, "{{site_url}}", html.EscapeString(siteURL))
	return templates.ConfirmationSubject, body, templates.FromName, nil
}
