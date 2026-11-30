package jobs

import (
	"encoding/json"
	"fmt"
)

// mergeParams 把脚本给的对象入参合并进任务自带的参数。
//
// 任务定义里的 params 是默认值，脚本传的覆盖同名键；
// 两边都是 JSON 对象字符串（MainBranch.Params 的形态）。
func mergeParams(base string, overlay map[string]any) (string, error) {
	merged := map[string]any{}

	if base != "" {
		if err := json.Unmarshal([]byte(base), &merged); err != nil {
			// 默认参数不是对象就忽略，脚本入参仍然生效
			merged = map[string]any{}
		}
	}
	for k, v := range overlay {
		merged[k] = v
	}

	raw, err := json.Marshal(merged)
	if err != nil {
		return "", fmt.Errorf("任务参数序列化失败: %w", err)
	}
	return string(raw), nil
}
