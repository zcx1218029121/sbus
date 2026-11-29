package bus

import (
	"errors"
	"fmt"
	"strings"

	"trcb/conf"
)

// ValidateConfig 校验总线配置。
//
// 放在 bus 包里是因为它是纯规则判断，不依赖装配层；
// 装配层（initialize）与接口层（api）都要用它，放这里可以避免互相引用。
func ValidateConfig(cfg conf.Bus) error {
	switch Role(cfg.Role) {
	case RoleStandalone, "":
		return nil
	case RoleMaster:
		if strings.TrimSpace(cfg.Secret) == "" {
			return errors.New("作为 master 必须配置总线密钥（Secret）")
		}
		return nil
	case RoleSlave:
		if strings.TrimSpace(cfg.MasterAddr) == "" {
			return errors.New("作为 slave 必须配置调度器地址（MasterAddr）")
		}
		if strings.TrimSpace(cfg.Secret) == "" {
			return errors.New("作为 slave 必须配置总线密钥（Secret）")
		}
		return nil
	default:
		return fmt.Errorf("未知角色 %q（master / slave / standalone）", cfg.Role)
	}
}
