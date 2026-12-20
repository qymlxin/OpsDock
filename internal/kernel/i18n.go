package kernel

import "strings"

const (
	LocaleZH = "zh-CN"
	LocaleEN = "en-US"
)

// SupportedLocales lists the system's active i18n locales (zh-CN default, en-US secondary).
var SupportedLocales = []string{LocaleZH, LocaleEN}

// ParseLocale resolves X-OpsDock-Locale / Accept-Language to zh-CN (default) or en-US.
func ParseLocale(header string) string {
	h := strings.ToLower(strings.TrimSpace(header))
	if strings.HasPrefix(h, "en") {
		return LocaleEN
	}
	return LocaleZH
}

// LocalizeErrorHint returns a concise human-readable hint for a machine ErrorCode in the requested locale.
func LocalizeErrorHint(code ErrorCode, locale string) string {
	loc := ParseLocale(locale)
	if loc == LocaleEN {
		switch code {
		case ErrCodeUnauthorized:
			return "Authentication required or session expired."
		case ErrCodeForbidden:
			return "Permission denied."
		case ErrCodeCapabilityDisabled:
			return "Capability or plugin is disabled."
		case ErrCodeApprovalRequired:
			return "Approval required before execution."
		case ErrCodeApprovalStale:
			return "Approval is stale for the current plan digest."
		case ErrCodeResultUnknown:
			return "Result unknown; reconcile before retrying."
		default:
			return ""
		}
	}
	switch code {
	case ErrCodeUnauthorized:
		return "未认证或会话已失效。"
	case ErrCodeForbidden:
		return "无权执行此操作。"
	case ErrCodeCapabilityDisabled:
		return "当前实例未启用该能力或插件。"
	case ErrCodeApprovalRequired:
		return "需要审批通过后方可执行。"
	case ErrCodeApprovalStale:
		return "审批已失效或与计划摘要不匹配。"
	case ErrCodeResultUnknown:
		return "执行结果未知，请先核查现场，禁止自动重放。"
	default:
		return ""
	}
}
