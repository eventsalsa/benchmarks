package domain

import "strings"

func isValidFullName(name string) bool {
	return strings.TrimSpace(name) != ""
}

func isValidCopyTitle(title string) bool {
	return strings.TrimSpace(title) != ""
}

func isValidEmail(email string) bool {
	trimmed := strings.TrimSpace(email)
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return false
	}
	return parts[0] != "" && parts[1] != ""
}

func isValidPhone(phone string) bool {
	digits := 0
	for _, r := range strings.TrimSpace(phone) {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == ' ' || r == '+' || r == '-' || r == '(' || r == ')':
			continue
		default:
			return false
		}
	}
	return digits >= 7
}

func isValidReturnCondition(condition string) bool {
	return condition == ConditionIntact || condition == ConditionDamaged
}

const (
	ConditionIntact  = "intact"
	ConditionDamaged = "damaged"
)
