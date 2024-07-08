package core

import (
	"encoding/json"
	"strconv"
	"time"
	"trcb"
	"trcb/global"
	"trcb/logger"
	"trcb/model"
)

// 充放电检查 双重检查 当脚本不执行或者没有下发充放电脚本时
func ChargeCheck() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		// 查询用户名为root的用户是否存在
		var user model.User
		if err := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error; err != nil {
			logger.Info("Failed to find user with username 'root': ", err)
		}
		groupData := groupData(global.GVA_STORE.All())
		handleBatteryData(groupData)
	}
}

// 处理电池数据
func handleBatteryData(groupData map[string]map[string][]trcb.Point) {
	batteryPoints, ok := groupData["battery"]
	if !ok {
		logger.Error("NO battery data available")
		return
	}
	checkNum, SOCNum := analyzeBatteryData(batteryPoints)
	switch {
	case len(checkNum) >= 2:
		handleMultipleInverters(checkNum)
	case len(checkNum) == 1:
		handleSingleInverter(checkNum)
	default:
		handleCharging(SOCNum)
	}
}

// 分析电池数据
func analyzeBatteryData(batteryPoints map[string][]trcb.Point) ([]*trcb.SocCheck, []*trcb.SocCheck) {
	var checkNum []*trcb.SocCheck
	var SOCNum []*trcb.SocCheck

	for deviceId, points := range batteryPoints {
		sid, err := strconv.Atoi(deviceId)
		if err != nil {
			logger.Error("转换失败...")
			continue
		}
		var soc, Rush int
		for _, v := range points {
			batteryInPlace := 0
			if v.Name == "batteryInPlace" {
				if v.Value == 1 {
					batteryInPlace = 1
				}
			}
			switch v.Name {
			case "chargingStart":
				Rush = int(v.Value)
			case "SOC":
				soc = int(v.Value)
				SOCNum = append(SOCNum, &trcb.SocCheck{Sid: uint16(sid), Soc: uint16(soc), ChargingState: uint16(Rush), BatteryInPlace: uint16(batteryInPlace)})
			case "SeriesConnection":
				if v.Value == 1 {
					checkNum = append(checkNum, &trcb.SocCheck{Sid: uint16(sid), Soc: uint16(soc)})
				}
			}
		}
	}
	return checkNum, SOCNum
}

func handleMultipleInverters(checkNum []*trcb.SocCheck) {
	for _, b := range checkNum {
		if b.Soc <= 20 {
			shutDownInverters()
			break
		}
	}
}

func handleSingleInverter(checkNum []*trcb.SocCheck) {
	shutDownInverters()
}

// 开启充电
func handleCharging(SOCNum []*trcb.SocCheck) {
	var user model.User
	if err := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error; err != nil {
		logger.Info("没有查询到柜子装接数据 请管理员下发 柜子的用户名密码 才能进行充电")
	}
	var noChargeTimes []model.NoChargeTime
	if user.NoChargeTimes == "" {
		user.NoChargeTimes = "[]"
	}
	stopCharging := false
	json.Unmarshal([]byte(user.NoChargeTimes), &noChargeTimes)
	now := time.Now().UnixMilli()
	if user.StartTs == 0 {
		user.StartTs = now - 1
	}
	timeLocal := time.Now().In(time.FixedZone("CST", 8*3600))
	for _, nt := range noChargeTimes {
		if user.EndTs == 0 {
			if timeLocal.Minute()+timeLocal.Hour()*60 < int(nt.EndHm) && timeLocal.Minute()+timeLocal.Hour()*60 > int(nt.StrHm) {
				stopCharging = true
			}
		} else if user.StartTs <= now && user.EndTs >= now {
			if timeLocal.Minute()+timeLocal.Hour()*60 < int(nt.EndHm) && timeLocal.Minute()+timeLocal.Hour()*60 > int(nt.StrHm) {
				stopCharging = true
			}
		}
	}
	for _, c := range SOCNum {
		mid := determineMid(c.Sid)
		pid := strconv.Itoa(int(c.Sid))
		if stopCharging {
			Write(mid, pid+"#chargingStart", 0)
		} else if c.Soc < 100 && c.ChargingState == 0 {
			Write(mid, pid+"#chargingStart", 1)
		}
		if c.Soc == 100 {
			Write(mid, pid+"#chargingStart", 0)
		}
	}
}

// 关闭所有逆变器
func shutDownInverters() {
	Write("3", "12#RemoteOnOffControl", 0)
	Write("0", "11#InverterSwitch", 0)
	for i := 1; i <= 10; i++ {
		mid := determineMid(uint16(i))
		pid := strconv.Itoa(i)
		Write(mid, pid+"#SeriesConnection", 0)
	}
}

// 确定 mid 值
func determineMid(sid uint16) string {
	if sid > 5 {
		return "1"
	}
	return "0"
}

// 将数据进行分组
func groupData(models []*trcb.Model) map[string]map[string][]trcb.Point {
	grouped := make(map[string]map[string][]trcb.Point)
	for _, model := range models {
		for _, point := range model.Points {
			if point.Er == true {
				typeKey := point.Meta["type"]     // 从map 中获取type 值
				deviceKey := point.Meta["device"] //从map 中获取device值
				if _, ok := grouped[typeKey]; !ok {
					grouped[typeKey] = make(map[string][]trcb.Point)
				}
				grouped[typeKey][deviceKey] = append(grouped[typeKey][deviceKey], point)
			}
		}
	}
	return grouped
}

// 写入函数
func Write(mid string, pid string, value uint16) {
	if dm, ok := global.GVA_DMS.Get(mid); ok {
		resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: pid, Value: float64(value)}}})
		if err != nil || len(resp.Points) == 0 {
			logger.Error("下发写入失败")
		}
		// 校验返回的值是否全部为成功 否则返回失败
		for _, p := range resp.Points {
			if p.StrValue != "ok" {
				logger.Error("下发写入失败")
			}
		}
	}
}
