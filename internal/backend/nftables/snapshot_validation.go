package nftables

import (
	"fmt"
	"strings"
)

func validateTableRules(table tableRef, rules string) error {
	trimmed := strings.TrimSpace(rules)
	opening := strings.IndexByte(trimmed, '{')
	if opening < 0 {
		return fmt.Errorf("missing table body")
	}
	header := strings.Fields(trimmed[:opening])
	if len(header) != 3 || header[0] != "table" || header[1] != table.Family || header[2] != table.Name {
		return fmt.Errorf("table declaration does not match snapshot metadata")
	}

	depth, closing := 0, -1
	inString, escaped, inComment := false, false, false
	visible := make([]byte, 0, len(trimmed))
	for index := 0; index < len(trimmed); index++ {
		character := trimmed[index]
		if inComment {
			if character == '\n' {
				inComment = false
				visible = append(visible, character)
			}
			continue
		}
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if character == '\\' {
				escaped = true
				continue
			}
			if character == '"' {
				inString = false
			}
			continue
		}
		switch character {
		case '#':
			inComment = true
		case '"':
			inString = true
			visible = append(visible, ' ')
		case '{':
			depth++
			visible = append(visible, character)
		case '}':
			depth--
			visible = append(visible, character)
			if depth < 0 {
				return fmt.Errorf("unbalanced table body")
			}
			if depth == 0 {
				closing = index
				index = len(trimmed)
			}
		default:
			visible = append(visible, character)
		}
	}
	if inString || depth != 0 || closing < opening {
		return fmt.Errorf("unbalanced table body")
	}
	if strings.TrimSpace(trimmed[closing+1:]) != "" {
		return fmt.Errorf("commands found outside owned table")
	}
	if containsIdentifier(string(visible), "include") {
		return fmt.Errorf("include directives are not allowed in a restore snapshot")
	}
	return nil
}

func containsIdentifier(value, target string) bool {
	start := -1
	for index := 0; index <= len(value); index++ {
		identifier := index < len(value) && ((value[index] >= 'a' && value[index] <= 'z') ||
			(value[index] >= 'A' && value[index] <= 'Z') || (value[index] >= '0' && value[index] <= '9') || value[index] == '_' || value[index] == '-')
		if identifier && start < 0 {
			start = index
		}
		if !identifier && start >= 0 {
			if value[start:index] == target {
				return true
			}
			start = -1
		}
	}
	return false
}
