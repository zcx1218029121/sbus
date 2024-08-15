package initialize

import (
	"trcb/core"
	"trcb/global"
)

func HttpServices() {
	r := core.Routers()

	if global.GVA_CONFIG.Local.Port == "" {
		err := r.Run(":9998")
		if err != nil {
			panic(err)
		}
	} else {
		err := r.Run(global.GVA_CONFIG.Local.Port)
		if err != nil {
			panic(err)
		}
	}
}
