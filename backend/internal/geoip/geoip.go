// Package geoip resolves public IP addresses and formats locations for the admin UI.
package geoip

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const DefaultEndpoint = "https://api.country.is"

type Location struct {
	Continent string `json:"continent"`
	Country   string `json:"country"`
	City      string `json:"city"`
}

var continentNamesZH = map[string]string{
	"AF": "非洲", "AN": "南极洲", "AS": "亚洲", "EU": "欧洲",
	"NA": "北美洲", "OC": "大洋洲", "SA": "南美洲",
}

// Lookup returns country.is codes and the provider's original city value.
func Lookup(ctx context.Context, client *http.Client, endpoint, rawIP string) (Location, bool) {
	ip := net.ParseIP(strings.TrimSpace(rawIP))
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return Location{}, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(endpoint, "/")+"/"+url.PathEscape(ip.String())+"?fields=city,continent", nil)
	if err != nil {
		return Location{}, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return Location{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Location{}, false
	}
	var location Location
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32*1024)).Decode(&location); err != nil {
		return Location{}, false
	}
	location.Continent = clean(location.Continent, 8)
	location.Country = clean(location.Country, 8)
	location.City = clean(location.City, 96)
	return location, location.Continent != "" || location.Country != "" || location.City != ""
}

// LabelZH renders "中文洲 - 中文国家 - provider city" in one field.
func LabelZH(location Location) string {
	parts := make([]string, 0, 3)
	if name := continentNamesZH[strings.ToUpper(location.Continent)]; name != "" {
		parts = append(parts, name)
	}
	if code := strings.ToUpper(strings.TrimSpace(location.Country)); code != "" {
		if region, err := language.ParseRegion(code); err == nil {
			if name := display.SimplifiedChinese.Regions().Name(region); name != "" {
				parts = append(parts, name)
			} else {
				parts = append(parts, code)
			}
		} else {
			parts = append(parts, code)
		}
	}
	if city := strings.TrimSpace(location.City); city != "" {
		parts = append(parts, city)
	}
	return strings.Join(parts, " - ")
}

func clean(value string, max int) string {
	value = strings.TrimSpace(value)
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	runes := []rune(value)
	if len(runes) > max {
		value = string(runes[:max])
	}
	return value
}
