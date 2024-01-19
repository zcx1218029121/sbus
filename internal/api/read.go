package api

import (
	"math"
	"sort"
	"strconv"
	"time"
	"trcb"
	"trcb/global"
	"trcb/logger"
	"trcb/model"
	"trcb/request"
	"trcb/response"

	"github.com/dgrijalva/jwt-go"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type ReadApi struct{}

// 读取一个
func (a *ReadApi) ReadOne(ctx *gin.Context) {
	id := ctx.Query("id")
	if vo, ok := global.GVA_STORE.Get(id); ok {
		response.OkWithData(vo, ctx)
	} else {
		response.FailWithMessage("not find'", ctx)
	}

}

// 读取点位
func (a *ReadApi) ReadAll(ctx *gin.Context) {
	response.OkWithData(global.GVA_STORE.All(), ctx)
}

// 手动采集 点位
func (a *ReadApi) Manual(ctx *gin.Context) {
	mreq := &request.ManualReadReq{}
	ctx.BindJSON(&mreq)
	if dm, ok := global.GVA_DMS.Get(mreq.ID); !ok {
		response.FailWithMessage("not find ", ctx)
	} else {
		if len(mreq.Points) == 0 {
			resp, err := dm.ReadAll()
			if err != nil {
				response.FailWithMessage(err.Error(), ctx)
				return
			} else {
				response.OkWithData(resp, ctx)
			}
		} else {
			resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Read, Points: mreq.Points})
			if err != nil {
				response.FailWithMessage(err.Error(), ctx)
				return
			} else {
				response.OkWithData(resp, ctx)
			}
		}

	}
}

// 边端获取仓室数据(针对换电柜使用)
func (r *ReadApi) GetAll(ctx *gin.Context) {
	//从缓存中获取数据
	modelsPtrs := global.GVA_STORE.All()
	// models := make([]*trcb.Model, len(modelsPtrs))
	groupData := groupData(modelsPtrs)
	//获取分组中电池数据
	batteryPoints, ok := groupData["battery"]
	if !ok {
		logger.Info("NO battery data available")
		return
	}
	entities := make([]response.Entity, len(batteryPoints))
	idx := 0

	for deviceKey, points := range batteryPoints {
		id, err := strconv.Atoi(deviceKey)
		if err != nil {
			logger.Error("Conversion exception")
		}
		var entity response.Entity
		for _, point := range points {
			//设置id
			entity.ID = id
			//设置soc
			if point.Name == "SOC" {
				entity.SOC = int(point.Value)
			}
			//仓门指示灯
			if point.Name == "cabinLight" {
				entity.CabinLight = int(point.Value)
			}
			//电池是否锁定
			param, err := global.GVA_PARAMS.GetParam(deviceKey)
			if err != nil {
				logger.Error("Database query failure")
			}
			if param != nil {
				entity.Lock = true
			} else {
				entity.Lock = false
			}
			//电池是否在线 0离线 1在线
			if point.Name == "batteryInPlace" {
				entity.Online = int(point.Value)
			}
			//电池电压 48 V 60V
			if point.Name == "Capacit   y_V" {
				if point.Value < 54 {
					entity.Voltage = 48
				} else {
					entity.Voltage = 60
				}
			}
		}
		entities[idx] = entity
		idx++
	}
	// 根据 ID 字段排序
	sort.Slice(entities, func(i, j int) bool {
		return entities[i].ID < entities[j].ID
	})
	response.OkWithData(entities, ctx)
}

// 获取编号以及数量信息
func (a *ReadApi) GetTheNumber(ctx *gin.Context) {
	//从缓存中获取数据
	modelsPtrs := global.GVA_STORE.All()
	groupData := groupData(modelsPtrs)
	//获取分组中电池数据
	batteryPoints, ok := groupData["battery"]
	if !ok {
		logger.Info("NO battery data available")
		return
	}
	Number := &response.Number{}
	//编号
	Number.SerialNumber = global.GVA_CONFIG.Local.Number
	Number.FortyEight = 0
	Number.SixtyFour = 0
	Number.Address = "中恒科技大厦9楼"
	Number.Phone = "400-100078954358"
	//统计48V 数量  判断是否在线  在判断>60
	for _, v := range batteryPoints {
		for _, point := range v {
			//电池在位情况
			if point.Name == "batteryInPlace" {
				if point.Value != float64(1) {
					//空仓状态
					Number.NilNumber++
				}
			}
			//电池容量
			if point.Name == "Capacity_V" {
				if point.Value < float64(54) && point.Value > float64(0) {
					Number.FortyEight++
				} else if point.Value > float64(54) {
					Number.SixtyFour++
				}
			}
		}
	}
	response.OkWithData(Number, ctx)
}

// 登录  curl -X POST -H "Content-Type: application/json" -d '{"password":"123456","name":"root"}' http://127.0.0.1:9999/api/read/login
func (a *ReadApi) LogIn(ctx *gin.Context) {
	reqLog := &request.LogIn{}
	err := ctx.BindJSON(&reqLog)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	Token := &response.Token{}
	//判断是否成功或者失败
	isbol := isValidUser("root", reqLog.Password)
	if isbol {
		tk, err := generateToken(reqLog.Name)
		if err != nil {
			logger.Info("获取token失败")
			Token.Code = 500
			Token.Token = "获取token失败"
			response.OkWithData(Token, ctx)
		}
		Token.Code = 200
		Token.UserNme = "root"
		Token.Token = tk
		response.OkWithData(Token, ctx)
	} else {
		logger.Info("登录失败")
		response.Fail(ctx)
	}
}

// 换电柜检测
func (a *ReadApi) CabinetDetection(ctx *gin.Context) {
	//从缓存中获取数据
	modelsPtrs := global.GVA_STORE.All()
	groupData := groupData(modelsPtrs)
	cabinetDetection := response.CabinetDetection{}
	//获取主控板数据
	mainData, ok := groupData["mainData"]
	if !ok {
		logger.Info("NO battery data available")
	}
	for _, v := range mainData {
		for _, point := range v {
			switch point.Name {
			case "temperature":
				//温度
				cabinetDetection.TePt = point.Value
			case "status":
				//烟感状态 0：正常  1：报警
				cabinetDetection.SoSmk = point.Value
			case "tiltSensing":
				//倾斜传感 0：正常  1：报警
				cabinetDetection.Tsg = point.Value
			case "WaterInvasionSensing":
				//水侵传感  0：正常  1：报警
				cabinetDetection.Wis = point.Value
			}
		}
	}
	//获取表计数据
	meterData, ok := groupData["meterData"]
	if !ok {
		logger.Info("NO battery data available")
	}
	for _, v := range meterData {
		for _, point := range v {
			switch point.Name {
			//相电压
			case "UA":
				cabinetDetection.AVg = roundTo2DecimalPlaces(point.Value)
				//电流
			case "IA":
				cabinetDetection.AEc = roundTo2DecimalPlaces(point.Value)
				//功率
			case "PA":
				cabinetDetection.APw = roundTo2DecimalPlaces(point.Value)
				//A相无功功率
			case "QA":
				cabinetDetection.ARPw = roundTo2DecimalPlaces(point.Value)
				//总无功功率
			case "Q":
				cabinetDetection.TalPw = roundTo2DecimalPlaces(point.Value)
				//正向有功总
			case "ONEEQP":
				cabinetDetection.PaPg = roundTo2DecimalPlaces(point.Value)
				//反向有功总
			case "ONEEQN":
				cabinetDetection.PaPt = roundTo2DecimalPlaces(point.Value)
			}
		}
	}
	response.OkWithData(cabinetDetection, ctx)
}

// 仓检测
func (a *ReadApi) WarehouseInspection(ctx *gin.Context) {
	//从缓存中获取数据
	modelsPtrs := global.GVA_STORE.All()
	groupData := groupData(modelsPtrs)
	//获取电池数据
	batteryData, ok := groupData["battery"]
	if !ok {
		logger.Info("NO battery data available")
		return
	}
	tables := []response.WarehouseInspection{}
	for key, v := range batteryData {
		table := response.WarehouseInspection{}
		id, err := strconv.Atoi(key)
		if err != nil {
			logger.Debug("转换id失败")
		}
		table.ID = int16(id)
		for _, point := range v {
			switch point.Name {
			case "dy":
				//电压
				table.Voltage = roundTo2DecimalPlaces(point.Value)
			case "electricCurrent":
				//电流
				table.ElectricCurrent = roundTo2DecimalPlaces(point.Value)
			case "power":
				//功率
				table.Power = roundTo2DecimalPlaces(point.Value)
			case "gateState":
				//门锁状态(0闭合 1打开)
				table.GateState = point.Value
			case "smokeStart":
				// 烟感状态 0：正常  1：报警
				table.SoSmk = point.Value
			case "temperature":
				//温度
				table.TePt = point.Value
			case "SOC":
				//电池soc
				table.SOC = point.Value
			case "batteryInPlace":
				//电池在位情况
				table.BatteryInPlace = point.Value
			case "chargingStart":
				//电池充放电状态
				if point.Value == 1 {
					table.ChargingStart = 1
				}
			case "SeriesConnection":
				//电池放电
				if point.Value == 1 {
					table.ChargingStart = 2
				}
			case "cabinLight":
				//仓状态 仓门指示灯(0空仓不亮 1绿灯电量%80以上 2红灯第一80 3黄灯电池故障 )
				table.CabinLight = int(point.Value)
			}
		}
		tables = append(tables, table)
	}
	//对数据做排序
	sort.Slice(tables, func(i, j int) bool {
		return tables[i].ID < tables[j].ID
	})
	response.OkWithData(tables, ctx)
}

// VTG 检测
func (a *ReadApi) VTGDetection(ctx *gin.Context) {
	tables := response.VTGDetection{}
	modelsPtrs := global.GVA_STORE.All()
	groupData := groupData(modelsPtrs)
	//获取表计数据
	meterData, ok := groupData["meterData"]
	if !ok {
		logger.Info("NO meterData data available")
		return
	}
	//表计检测
	for _, v := range meterData {
		for _, point := range v {
			switch point.Name {
			case "UA":
				//电压
				tables.DischargeVoltage = roundTo2DecimalPlaces(point.Value)
				tables.ItVoltage = roundTo2DecimalPlaces(point.Value)
			case "IA":
				//电流
				tables.DischargeEC = roundTo2DecimalPlaces(point.Value)
				tables.ItElectricCurrent = roundTo2DecimalPlaces(point.Value)
			case "chargingPower":
				//功率
				tables.DischargePower = roundTo2DecimalPlaces(point.Value)
			}
		}
	}
	//逆变器检测
	inverter, ok := groupData["inverter"]
	if !ok {
		logger.Info("NO inverter data available")
		return
	}
	for _, v := range inverter {
		for _, point := range v {
			if point.Name == "dischargePower" {
				//放电功率
				tables.ItPower = roundTo2DecimalPlaces(point.Value)
			}
			if point.Name == "PV_Generation_Today" {
				//当日放电电量
				tables.DischargeCapacity = roundTo2DecimalPlaces(point.Value)
			}
		}
	}
	var num = make(map[string]string, 10)
	//逆变器检测
	battery, ok := groupData["battery"]
	if !ok {
		logger.Info("NO inverter data available")
		return
	}
	for key, v := range battery {
		for _, point := range v {
			if point.Name == "SeriesConnection" {
				if point.Value == 1 {
					num[key] = key
				}
			}
		}
	}
	wareh := []response.WarehouseInspection{}
	for key, v := range battery {
		for knum, _ := range num {
			if key == knum {
				tab := response.WarehouseInspection{}
				id, err := strconv.Atoi(key)
				if err != nil {
					logger.Debug("转换id失败")
				}
				tab.ID = int16(id)
				for _, point := range v {
					switch point.Name {
					case "SeriesConnection":
						tab.ChargingStart = point.Value
					case "SOC":
						tab.SOC = point.Value
					case "electricCurrent":
						//电流
						tab.ElectricCurrent = roundTo2DecimalPlaces(point.Value)
					case "power":
						//功率
						tab.Power = roundTo2DecimalPlaces(point.Value)
					case "voltage":
						//电压
						tab.Voltage = roundTo2DecimalPlaces(point.Value)
					}
				}
				wareh = append(wareh, tab)
			}
		}
	}
	tables.WarehouseInspection = wareh
	response.OkWithData("VTG检测", ctx)
}

// 开启关闭VTG
func (r *ReadApi) StartVTG(ctx *gin.Context) {
	start := response.VTGstr{}
	ctx.BindJSON(&start)
	modelsPtrs := global.GVA_STORE.All()
	groupData := groupData(modelsPtrs)
	//逆变器检测
	battery, ok := groupData["battery"]
	if !ok {
		logger.Info("NO inverter data available")
		return
	}
	//判断是否有开启逆变
	var num = make(map[string]string, 10)
	for key, v := range battery {
		for _, point := range v {
			if point.Name == "SeriesConnection" {
				if point.Value == 1 {
					num[key] = key
				}
			}
		}
	}
	//开启逆变
	if start.Start == 0 {
		//判断开启逆变的电池是否大于2
		if len(num) >= 2 {
			//开启主控逆变
			if dm, ok := global.GVA_DMS.Get("0"); ok {
				resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "11#InverterSwitch", Value: float64(1)}}})
				if err != nil {
					response.OkWithData("写入失败", ctx)
				}
				if len(resp.Points) == 0 {
					response.OkWithData("缓存中没有该采集数据", ctx)
				}
				// 校验返回的值是否全部为成功 否则返回失败
				for _, p := range resp.Points {
					if p.StrValue != "ok" {
						response.OkWithData("写入失败", ctx)
					}
				}
			}
			//逆变器检测
			inverter, ok := groupData["inverter"]
			if !ok {
				logger.Info("NO inverter data available")
				return
			}
			//使用异步开启
			go func() {
				//判断逆变器状态
				for {
					for _, v := range inverter {
						for _, point := range v {
							if point.Name == "SysState" {
								if point.Value == 0 || point.Value == 1 {
									//设置最大使能拉
									if dm, ok := global.GVA_DMS.Get("3"); ok {
										_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "12#powerControlEnablePull", Value: float64(1)}}})
										if err != nil {
											response.OkWithData("写入失败", ctx)
										}
									}
									//设置最大放电功率
									if dm, ok := global.GVA_DMS.Get("3"); ok {
										_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "12#ActivePowerExportLimit", Value: float64(100)}}})
										if err != nil {
											response.OkWithData("写入失败", ctx)
										}
									}
									//开启远程
									if dm, ok := global.GVA_DMS.Get("3"); ok {
										_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "12#RemoteOnOffControl", Value: float64(1)}}})
										if err != nil {
											response.OkWithData("写入失败", ctx)
										}
									}
									break
								}
							}
						}
					}
				}
			}()
		} else {
			response.OkWithData("放电电池小于2个不能放电", ctx)
		}
	} else {
		//结束逆变
		//关闭远程
		if dm, ok := global.GVA_DMS.Get("3"); ok {
			_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "12#RemoteOnOffControl", Value: float64(0)}}})
			if err != nil {
				response.OkWithData("写入失败", ctx)
			}
		}
		//关闭主控
		if dm, ok := global.GVA_DMS.Get("0"); ok {
			_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "11#InverterSwitch", Value: float64(0)}}})
			if err != nil {
				response.OkWithData("写入失败", ctx)
			}
		}
		for _, v := range num {
			pid, err := strconv.Atoi(v)
			if err != nil {
				logger.Info("转换失败在read.go 531行")
			}
			var mid string
			if pid > 5 {
				mid = "1"
			} else {
				mid = "0"
			}
			if dm, ok := global.GVA_DMS.Get(mid); ok {
				_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "#InverterSwitch", Value: float64(0)}}})
				if err != nil {
					response.OkWithData("写入失败", ctx)
				}
			}
		}

	}
	response.OkWithData(start, ctx)
}

// 获取token
func generateToken(username string) (string, error) {
	// 设置令牌过期时间
	expirationTime := time.Now().Add(15 * time.Minute)
	// 创建 JWT 载荷
	claims := &model.CustomClaims{
		Username: username,
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: expirationTime.Unix(),
		},
	}
	// 使用 HMAC SHA-256 签名方法和密钥创建 JWT 签名字符串
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(global.GVA_TOKEN)
	if err != nil {
		return "", err
	}
	return tokenString, nil
}

// 登录校验
func isValidUser(username, password string) bool {
	var user model.User
	// 使用GORM的WHERE方法按用户名查找用户
	error := global.GVA_USER_DB.Where("username = ?", username).First(&user).Error
	if error != nil {
		logger.Info("查找用户失败")
		return false
	}
	// 使用bcrypt.CompareHashAndPassword验证密码
	err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		logger.Info("验证密码失败", err.Error())
		return false
	}
	return true
}

// 将数据进行分组
func groupData(models []*trcb.Model) map[string]map[string][]trcb.Point {
	grouped := make(map[string]map[string][]trcb.Point)
	for _, model := range models {
		if model.Points != nil {
			for _, point := range model.Points {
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

// 保留两位小数
func roundTo2DecimalPlaces(num float64) float64 {
	return math.Round(num*100) / 100
}
