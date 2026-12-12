package handlers

import (
	"context"
	"errors"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/geoip"
	"github.com/jeason/starpleats/internal/marketing"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/priceupdates"
	"gorm.io/gorm"
)

type PriceUpdateHandler struct {
	Service   *priceupdates.Service
	Marketing *marketing.Service
}

func NewPriceUpdateHandler(service *priceupdates.Service, marketingService *marketing.Service) *PriceUpdateHandler {
	return &PriceUpdateHandler{Service: service, Marketing: marketingService}
}

type inventoryPriceBroadcastInput struct {
	TemplateID      uint   `json:"template_id"`
	InventoryPrices string `json:"inventory_prices"`
	Confirmed       bool   `json:"confirmed"`
}

func (h *PriceUpdateHandler) PreviewInventoryPriceBroadcast(c *gin.Context) {
	template, body, recipients, err := h.prepareInventoryPriceBroadcast(c, false)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	OK(c, gin.H{"template_id": template.ID, "subject": template.Subject, "body": body, "recipient_count": recipients})
}

func (h *PriceUpdateHandler) BroadcastInventoryPrices(c *gin.Context) {
	template, body, _, err := h.prepareInventoryPriceBroadcast(c, true)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	now := time.Now()
	campaign := models.MarketingCampaign{
		Kind: models.MarketingCampaignKindInventoryPrices, TemplateID: &template.ID,
		Name: "Inventory prices · " + now.Format("2006-01-02 15:04"), Subject: template.Subject, Body: body, Status: "draft",
	}
	if err := h.Service.DB.WithContext(c.Request.Context()).Create(&campaign).Error; err != nil {
		Internal(c, err)
		return
	}
	started, err := h.Marketing.Start(c.Request.Context(), campaign.ID)
	if err != nil {
		Internal(c, err)
		return
	}
	go func(campaignID uint) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		_ = h.Marketing.Deliver(ctx, campaignID)
	}(campaign.ID)
	c.JSON(http.StatusAccepted, R{Code: 0, Message: "inventory price broadcast started", Data: started})
}

func (h *PriceUpdateHandler) ListInventoryPriceBroadcasts(c *gin.Context) {
	page, size := Page(c)
	var rows []models.MarketingCampaign
	var total int64
	tx := h.Service.DB.Model(&models.MarketingCampaign{}).Where("kind = ?", models.MarketingCampaignKindInventoryPrices)
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *PriceUpdateHandler) prepareInventoryPriceBroadcast(c *gin.Context, requireConfirmation bool) (models.MarketingTemplate, string, int, error) {
	var input inventoryPriceBroadcastInput
	if err := c.ShouldBindJSON(&input); err != nil {
		return models.MarketingTemplate{}, "", 0, errors.New("invalid request body")
	}
	if input.TemplateID == 0 {
		return models.MarketingTemplate{}, "", 0, errors.New("select an email template")
	}
	if requireConfirmation && !input.Confirmed {
		return models.MarketingTemplate{}, "", 0, errors.New("broadcast confirmation is required")
	}
	if strings.TrimSpace(input.InventoryPrices) == "" {
		return models.MarketingTemplate{}, "", 0, errors.New("today's inventory prices are required")
	}
	var template models.MarketingTemplate
	if err := h.Service.DB.WithContext(c.Request.Context()).First(&template, input.TemplateID).Error; err != nil {
		return models.MarketingTemplate{}, "", 0, errors.New("selected template does not exist")
	}
	body, err := inventoryPriceBroadcastBody(template.Body, input.InventoryPrices)
	if err != nil {
		return models.MarketingTemplate{}, "", 0, err
	}
	var recipients int64
	if err := h.Service.DB.WithContext(c.Request.Context()).Model(&models.PriceSubscriber{}).Where("status = ? AND daily_price_updates = ?", "active", true).Count(&recipients).Error; err != nil {
		return models.MarketingTemplate{}, "", 0, err
	}
	return template, body, int(recipients), nil
}

func inventoryPriceBroadcastBody(templateBody, inventoryPrices string) (string, error) {
	if !strings.Contains(templateBody, "{{today_inventory_prices}}") {
		return "", errors.New("template must include {{today_inventory_prices}}")
	}
	prices := html.EscapeString(strings.TrimSpace(inventoryPrices))
	prices = strings.ReplaceAll(prices, "\r\n", "\n")
	prices = strings.ReplaceAll(prices, "\n", "<br>")
	return strings.ReplaceAll(templateBody, "{{today_inventory_prices}}", prices), nil
}

func (h *PriceUpdateHandler) Subscribe(c *gin.Context) {
	var body struct {
		Email             string `json:"email" binding:"required"`
		Locale            string `json:"locale"`
		Website           string `json:"website"`
		InventoryUpdates  bool   `json:"inventory_updates"`
		DailyPriceUpdates bool   `json:"daily_price_updates"`
		MarketingEmails   bool   `json:"marketing_emails"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "email is required")
		return
	}
	// 蜜罐字段被机器人填写时仍返回成功，但不发送邮件。
	if body.Website != "" {
		c.Status(http.StatusAccepted)
		return
	}
	preferences := priceupdates.SubscriptionPreferences{InventoryUpdates: body.InventoryUpdates, DailyPriceUpdates: body.DailyPriceUpdates, MarketingEmails: body.MarketingEmails}
	clientIP := c.ClientIP()
	err := h.Service.Subscribe(c.Request.Context(), body.Email, body.Locale, clientIP, preferences)
	if err != nil {
		if errors.Is(err, priceupdates.ErrAlreadySubscribed) {
			c.JSON(http.StatusConflict, R{Code: http.StatusConflict, Message: "email is already subscribed"})
			return
		}
		if errors.Is(err, priceupdates.ErrMailUnavailable) {
			go h.enrichSubscriberLocationByEmail(body.Email, clientIP)
			c.JSON(http.StatusAccepted, R{
				Code:    0,
				Message: "subscription active; success email delivery is pending",
				Data:    gin.H{"subscribed": true, "success_email_sent": false},
			})
			return
		}
		if errors.Is(err, priceupdates.ErrSubscriptionRateLimited) {
			c.Header("Retry-After", "300")
			c.JSON(http.StatusTooManyRequests, R{Code: http.StatusTooManyRequests, Message: "email limit reached; try again in 5 minutes"})
			return
		}
		if strings.Contains(err.Error(), "invalid email") || strings.Contains(err.Error(), "select at least one") {
			BadRequest(c, err.Error())
			return
		}
		Internal(c, err)
		return
	}
	go h.enrichSubscriberLocationByEmail(body.Email, clientIP)
	c.JSON(http.StatusAccepted, R{Code: 0, Message: "subscription active", Data: gin.H{"subscribed": true, "success_email_sent": true}})
}

func (h *PriceUpdateHandler) enrichSubscriberLocationByEmail(email, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), inquiryGeoTimeout)
	defer cancel()
	location, ok := geoip.Lookup(ctx, inquiryGeoClient, geoip.DefaultEndpoint, ip)
	if !ok {
		return
	}
	if err := h.Service.DB.Model(&models.PriceSubscriber{}).Where("email = ? AND source_ip = ?", strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(ip)).Updates(map[string]interface{}{
		"source_continent": location.Continent,
		"source_country":   location.Country,
		"source_city":      location.City,
	}).Error; err != nil {
		log.Printf("price subscriber source enrichment save failed: %v", err)
	}
}

func (h *PriceUpdateHandler) GetPreferences(c *gin.Context) {
	var body struct {
		AccessKey string `json:"key" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "invalid settings link")
		return
	}
	preferences, err := h.Service.GetPreferences(c.Request.Context(), body.AccessKey)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		NotFound(c, "subscription not found")
		return
	}
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, preferences)
}

func (h *PriceUpdateHandler) UpdatePreferences(c *gin.Context) {
	var body struct {
		AccessKey         string `json:"key" binding:"required"`
		InventoryUpdates  bool   `json:"inventory_updates"`
		DailyPriceUpdates bool   `json:"daily_price_updates"`
		MarketingEmails   bool   `json:"marketing_emails"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "invalid subscription settings")
		return
	}
	preferences, err := h.Service.UpdatePreferences(c.Request.Context(), body.AccessKey, priceupdates.SubscriptionPreferences{
		InventoryUpdates: body.InventoryUpdates, DailyPriceUpdates: body.DailyPriceUpdates, MarketingEmails: body.MarketingEmails,
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		NotFound(c, "subscription not found")
		return
	}
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, preferences)
}

func (h *PriceUpdateHandler) UnsubscribeAllPreferences(c *gin.Context) {
	var body struct {
		AccessKey string `json:"key" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "invalid subscription settings")
		return
	}
	preferences, err := h.Service.UnsubscribeAllByAccessKey(c.Request.Context(), body.AccessKey)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		NotFound(c, "subscription not found")
		return
	}
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, preferences)
}

func (h *PriceUpdateHandler) Confirm(c *gin.Context) {
	clientIP := c.ClientIP()
	accessKey, ok, err := h.Service.Confirm(c.Request.Context(), c.Query("token"), clientIP)
	if err != nil {
		Internal(c, err)
		return
	}
	if ok {
		go h.enrichSubscriberLocation(accessKey, clientIP)
		c.Redirect(http.StatusSeeOther, priceupdates.SubscriptionSettingsURL("", accessKey))
		return
	}
	renderSubscriptionResult(c, ok, "Subscription confirmed", "Your daily price updates are now active.", "Invalid or expired confirmation link")
}

// enrichSubscriberLocation uses the shared GeoIP resolver without delaying the
// confirmation redirect.
func (h *PriceUpdateHandler) enrichSubscriberLocation(accessKey, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), inquiryGeoTimeout)
	defer cancel()
	location, ok := geoip.Lookup(ctx, inquiryGeoClient, geoip.DefaultEndpoint, ip)
	if !ok {
		return
	}
	if err := h.Service.DB.Model(&models.PriceSubscriber{}).Where("access_key = ?", accessKey).Updates(map[string]interface{}{
		"source_continent": location.Continent,
		"source_country":   location.Country,
		"source_city":      location.City,
	}).Error; err != nil {
		log.Printf("price subscriber source enrichment save failed: %v", err)
	}
}

func (h *PriceUpdateHandler) Unsubscribe(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		token := html.EscapeString(c.Query("token"))
		c.Header("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline' https://www.google.com/recaptcha/ https://www.gstatic.com/recaptcha/; style-src 'unsafe-inline'; img-src data: https://www.google.com/recaptcha/; frame-src https://www.google.com/recaptcha/; connect-src 'self' https://www.google.com/recaptcha/; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Unsubscribe</title></head><body style="font-family:Arial,sans-serif;background:#f8fafc;padding:48px 20px;color:#0f172a"><main style="max-width:560px;margin:auto;background:white;padding:36px;border-radius:16px"><h1>Unsubscribe from price updates?</h1><p>You will stop receiving the daily wholesale price email.</p><form method="post" action="/api/public/price-subscriptions/unsubscribe?token=`+token+`"><div id="captcha"></div><button style="background:#1d4ed8;color:white;border:0;border-radius:8px;padding:12px 18px">Confirm unsubscribe</button><p id="error" role="alert"></p></form></main><script>
const form=document.querySelector('form'), box=document.getElementById('captcha'), error=document.getElementById('error');
let config,challenge,widget;
function loadScript(src){return new Promise((resolve,reject)=>{let script=document.createElement('script');script.src=src;script.onload=resolve;script.onerror=reject;document.head.append(script)})}
async function setup(){const result=await (await fetch('/api/public/form-captcha/config',{cache:'no-store'})).json();if(result.code!==0)throw Error('Verification unavailable');config=result.data;
 if(config.mode==='image'){const result=await (await fetch('/api/public/form-captcha/challenge',{method:'POST'})).json();if(result.code!==0)throw Error('Verification unavailable');challenge=result.data;box.innerHTML='<label>Verification code <input name="captcha_code" required inputmode="numeric" maxlength="6"></label><br><img alt="Verification code" width="240" height="80"><button type="button" id="refresh">New image</button>';box.querySelector('img').src=challenge.image;box.querySelector('#refresh').onclick=setup}
 if(config.mode==='recaptcha_v2'||config.mode==='recaptcha_v3'){await loadScript('https://www.google.com/recaptcha/api.js?render='+(config.mode==='recaptcha_v3'?encodeURIComponent(config.site_key):'explicit'));await new Promise(resolve=>grecaptcha.ready(resolve));if(config.mode==='recaptcha_v2')widget=grecaptcha.render(box,{sitekey:config.site_key})}
}
setup().catch(()=>error.textContent='Verification unavailable. Please reload.');
form.addEventListener('submit',async event=>{event.preventDefault();error.textContent='';try{if(!config)throw Error('Verification unavailable');const proof={};if(config.mode==='image'){proof.captcha_id=challenge.id;proof.captcha_code=form.elements.captcha_code.value}else if(config.mode==='recaptcha_v2'){proof.recaptcha_token=grecaptcha.getResponse(widget);if(!proof.recaptcha_token)throw Error('Complete the verification')}else if(config.mode==='recaptcha_v3'){proof.recaptcha_token=await grecaptcha.execute(config.site_key,{action:'unsubscribe'})}const response=await fetch(form.action,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(proof)});if(!response.ok&&response.headers.get('content-type').includes('application/json')){const result=await response.json();throw Error(result.message||'Verification failed')}document.open();document.write(await response.text());document.close()}catch(e){error.textContent=e.message||'Verification failed';if(config.mode==='image')setup().catch(()=>{});if(config.mode==='recaptcha_v2'&&widget!==undefined)grecaptcha.reset(widget)}});
</script></body></html>`))
		return
	}
	ok, err := h.Service.Unsubscribe(c.Request.Context(), c.Query("token"))
	if err != nil {
		Internal(c, err)
		return
	}
	renderSubscriptionResult(c, ok, "Unsubscribed", "You will no longer receive daily price updates.", "Invalid or expired unsubscribe link")
}

func renderSubscriptionResult(c *gin.Context, ok bool, title, detail, failure string) {
	if !ok {
		title, detail = failure, "The link may already have been used."
	}
	status := http.StatusOK
	if !ok {
		status = http.StatusBadRequest
	}
	c.Data(status, "text/html; charset=utf-8", []byte(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>`+title+`</title></head><body style="font-family:Arial,sans-serif;background:#f8fafc;padding:48px 20px;color:#0f172a"><main style="max-width:560px;margin:auto;background:white;padding:36px;border-radius:16px"><h1>`+title+`</h1><p>`+detail+`</p><a href="/">Return to website</a></main></body></html>`))
}

func (h *PriceUpdateHandler) ListSubscribers(c *gin.Context) {
	page, size := Page(c)
	var rows []models.PriceSubscriber
	var total int64
	tx := h.Service.DB.Model(&models.PriceSubscriber{})
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		tx = tx.Where("email LIKE ?", "%"+q+"%")
	}
	if status := c.Query("status"); status != "" {
		tx = tx.Where("status = ?", status)
	}
	if acquisitionType := strings.TrimSpace(c.Query("acquisition_type")); acquisitionType != "" {
		tx = tx.Where("acquisition_type = ?", acquisitionType)
	}
	tx.Count(&total)
	if err := tx.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *PriceUpdateHandler) UpdateSubscriber(c *gin.Context) {
	var input struct {
		Status             string `json:"status" binding:"required"`
		InventoryUpdates   bool   `json:"inventory_updates"`
		DailyPriceUpdates  bool   `json:"daily_price_updates"`
		MarketingEmails    bool   `json:"marketing_emails"`
		UnsubscribedByUser bool   `json:"unsubscribed_by_user"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid subscriber settings")
		return
	}
	if input.Status != "active" && input.Status != "unsubscribed" {
		BadRequest(c, "status must be active or unsubscribed")
		return
	}
	if input.Status == "active" && !input.InventoryUpdates && !input.DailyPriceUpdates && !input.MarketingEmails {
		BadRequest(c, "select at least one email type for an active subscriber")
		return
	}
	var subscriber models.PriceSubscriber
	if err := h.Service.DB.First(&subscriber, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "subscriber not found")
			return
		}
		Internal(c, err)
		return
	}
	updates := map[string]interface{}{
		"status": input.Status, "inventory_updates": input.InventoryUpdates,
		"daily_price_updates": input.DailyPriceUpdates, "marketing_emails": input.MarketingEmails,
	}
	if input.Status == "unsubscribed" {
		now := time.Now()
		updates["inventory_updates"] = false
		updates["daily_price_updates"] = false
		updates["marketing_emails"] = false
		updates["unsubscribed_at"] = now
		updates["unsubscribed_by_user"] = input.UnsubscribedByUser
	} else {
		updates["unsubscribed_at"] = nil
		updates["unsubscribed_by_user"] = false
		updates["disabled_at"] = nil
		updates["disabled_reason"] = ""
	}
	if err := h.Service.DB.Model(&subscriber).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := h.Service.DB.First(&subscriber, subscriber.ID).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, subscriber)
}

func (h *PriceUpdateHandler) GetEmailTemplates(c *gin.Context) {
	templates, err := h.Service.EmailTemplateSettings(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, templates)
}

func (h *PriceUpdateHandler) UpdateEmailTemplates(c *gin.Context) {
	var body priceupdates.EmailTemplates
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "invalid email template")
		return
	}
	templates, err := h.Service.SaveEmailTemplateSettings(c.Request.Context(), body)
	if err != nil {
		if errors.Is(err, priceupdates.ErrInvalidEmailTemplates) {
			BadRequest(c, strings.TrimPrefix(err.Error(), priceupdates.ErrInvalidEmailTemplates.Error()+": "))
			return
		}
		Internal(c, err)
		return
	}
	OK(c, templates)
}

func (h *PriceUpdateHandler) DisableSubscriber(c *gin.Context) {
	if err := h.Service.DB.Model(&models.PriceSubscriber{}).Where("id = ?", c.Param("id")).Updates(map[string]interface{}{
		"status": "unsubscribed", "unsubscribed_at": time.Now(), "inventory_updates": false, "daily_price_updates": false, "marketing_emails": false,
	}).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"disabled": true})
}

func (h *PriceUpdateHandler) ResendConfirmation(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		BadRequest(c, "invalid subscriber id")
		return
	}
	if err := h.Service.ResendConfirmation(c.Request.Context(), uint(id)); err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			NotFound(c, "subscriber not found")
		case errors.Is(err, priceupdates.ErrSubscriberNotPending):
			BadRequest(c, "仅 pending 状态可以重发订阅邮件")
		case errors.Is(err, priceupdates.ErrMailUnavailable):
			BadRequest(c, "邮件服务未配置或暂时不可用")
		default:
			Internal(c, err)
		}
		return
	}
	OK(c, gin.H{"resent": true})
}
