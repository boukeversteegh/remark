package main

// A deliberately small projection of the inline basename syntax emitted by
// Remark's paste handler. It does not resolve Markdown generally or open files.
import "strings"

func conversationImages(body string) []conversationImage {
	out := []conversationImage{}
	fenceByte := byte(0)
	fenceCount := 0
	inComment := false
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if !inComment && indent <= 3 && len(trimmed) > 0 && (trimmed[0] == '`' || trimmed[0] == '~') {
			count := 0
			for count < len(trimmed) && trimmed[count] == trimmed[0] {
				count++
			}
			if count >= 3 {
				if fenceCount == 0 {
					fenceByte = trimmed[0]
					fenceCount = count
					continue
				}
				if trimmed[0] == fenceByte && count >= fenceCount && strings.TrimSpace(trimmed[count:]) == "" {
					fenceCount = 0
					continue
				}
			}
		}
		if fenceCount > 0 || indent >= 4 {
			continue
		}
		for i := 0; i < len(line); {
			if inComment {
				end := strings.Index(line[i:], "-->")
				if end < 0 {
					break
				}
				i += end + 3
				inComment = false
				continue
			}
			if strings.HasPrefix(line[i:], "<!--") {
				inComment = true
				i += 4
				continue
			}
			if line[i] == '\\' {
				i += 2
				continue
			}
			if line[i] == '`' {
				count := 1
				for i+count < len(line) && line[i+count] == '`' {
					count++
				}
				j := i + count
				found := false
				for j < len(line) {
					if line[j] != '`' {
						j++
						continue
					}
					end := j
					for end < len(line) && line[end] == '`' {
						end++
					}
					if end-j == count {
						i = end
						found = true
						break
					}
					j = end
				}
				if !found {
					i += count
				}
				continue
			}
			if strings.HasPrefix(line[i:], "![") {
				end := strings.Index(line[i+2:], "](")
				if end >= 0 {
					altEnd := i + 2 + end
					targetStart := altEnd + 2
					close := strings.IndexByte(line[targetStart:], ')')
					if close >= 0 {
						destination := line[targetStart : targetStart+close]
						if destination != "" && destination != "." && destination != ".." && imageNameRe.ReplaceAllString(destination, "") == destination {
							out = append(out, conversationImage{destination, line[i+2 : altEnd], "local-relative"})
							i = targetStart + close + 1
							continue
						}
					}
				}
			}
			i++
		}
	}
	return out
}
