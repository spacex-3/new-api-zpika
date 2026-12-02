package setting

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// A single option keeps each template update atomic without a schema change.
const BarkNotificationsOptionKey = "BarkNotifications"

type BarkEventTemplate struct {
	Enabled bool   `json:"enabled"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}

type BarkNotifications struct {
	Recharge     BarkEventTemplate `json:"recharge"`
	ChannelError BarkEventTemplate `json:"channel_error"`
}

var barkPlaceholder = regexp.MustCompile(`\{\{([A-Za-z][A-Za-z0-9]*)\}\}`)

var rechargeFields = []string{"Name", "ID", "Email", "PaidRMB", "AddedBalance", "RemainingBalance", "CumulativePaidRMB", "TodayPaidRMB", "CustomerTodayPaidRMB", "Date", "OrderID", "PaymentProvider"}
var channelErrorFields = []string{"Name", "ID", "Count", "ErrorCode", "StatusCode"}

func DefaultBarkNotifications() BarkNotifications {
	return BarkNotifications{
		Recharge:     BarkEventTemplate{Enabled: true},
		ChannelError: BarkEventTemplate{Enabled: true},
	}
}

func ParseBarkNotifications(raw string) (BarkNotifications, error) {
	result := DefaultBarkNotifications()
	if raw == "" {
		return result, nil
	}
	if len(raw) > 32768 || !strings.HasPrefix(strings.TrimSpace(raw), "{") || common.UnmarshalJsonStr(raw, &result) != nil {
		return result, common.NewMessage("Invalid Bark notification settings")
	}
	for _, event := range []struct {
		template BarkEventTemplate
		fields   []string
	}{{result.Recharge, rechargeFields}, {result.ChannelError, channelErrorFields}} {
		if len(event.template.Title) > 512 || len(event.template.Body) > 8192 {
			return result, common.NewMessage("Bark title or body is too long")
		}
		for _, value := range []string{event.template.Title, event.template.Body} {
			if err := validateBarkTemplate(value, event.fields); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

func validateBarkTemplate(value string, fields []string) error {
	allowed := make(map[string]bool, len(fields))
	for _, field := range fields {
		allowed[field] = true
	}
	valid := true
	rest := barkPlaceholder.ReplaceAllStringFunc(value, func(match string) string {
		if !allowed[match[2:len(match)-2]] {
			valid = false
		}
		return ""
	})
	if !valid || strings.Contains(rest, "{{") || strings.Contains(rest, "}}") || strings.ContainsRune(value, '\x00') {
		return common.NewMessage("Unknown or invalid Bark template field")
	}
	return nil
}

func GetBarkNotifications() BarkNotifications {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[BarkNotificationsOptionKey]
	common.OptionMapRWMutex.RUnlock()
	settings, err := ParseBarkNotifications(raw)
	if err != nil {
		return DefaultBarkNotifications()
	}
	return settings
}

// Only literal placeholders are expanded, once. Values cannot execute templates,
// SQL, or introduce other placeholders through a customer/channel name.
func RenderBarkTemplate(template, fallback string, values map[string]any) string {
	if strings.TrimSpace(template) == "" {
		return fallback
	}
	rendered := barkPlaceholder.ReplaceAllStringFunc(template, func(match string) string {
		if value, ok := values[match[2:len(match)-2]]; ok {
			return fmt.Sprint(value)
		}
		return "-"
	})
	if strings.TrimSpace(rendered) == "" {
		return fallback
	}
	return rendered
}

func (t BarkEventTemplate) NeedsDailyRechargeTotal() bool {
	return strings.TrimSpace(t.Body) == "" || strings.Contains(t.Title+t.Body, "{{TodayPaidRMB}}") || strings.Contains(t.Title+t.Body, "{{CustomerTodayPaidRMB}}")
}
