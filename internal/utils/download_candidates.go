package utils

import "strings"

// BuildDownloadCandidates 根据下载加速前缀生成候选 URL 列表：
//   - "{url}" 或 "direct"：原样使用目标地址；
//   - 含 "{url}" 的前缀：替换占位符；
//   - 其它前缀：前缀 + "/" + 目标。
//
// 结果去重；若目标地址不在列表内则追加到末尾，保证至少尝试一次直连。
//
// 原先 handlers.buildDownloadCandidates 与 ghrelease.buildCandidateURLs 是同一
// 算法的两份拷贝，收敛到这里，避免两处行为漂移。
func BuildDownloadCandidates(target string, prefixes []string) []string {
	out := make([]string, 0, len(prefixes)+1)
	seen := make(map[string]struct{}, len(prefixes)+1)
	for _, p := range prefixes {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var candidate string
		switch {
		case p == "{url}" || strings.EqualFold(p, "direct"):
			candidate = target
		case strings.Contains(p, "{url}"):
			candidate = strings.ReplaceAll(p, "{url}", target)
		default:
			candidate = strings.TrimRight(p, "/") + "/" + target
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		out = append(out, candidate)
	}
	if _, ok := seen[target]; !ok {
		out = append(out, target)
	}
	return out
}
