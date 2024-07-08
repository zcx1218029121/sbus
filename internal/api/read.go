package api

import (
	"math"
	"math/rand"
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
	// //从缓存中获取数据
	// modelsPtrs := global.GVA_STORE.All()
	// // models := make([]*trcb.Model, len(modelsPtrs))
	// groupData := groupData(modelsPtrs)
	// //获取分组中电池数据
	// batteryPoints, ok := groupData["battery"]
	// if !ok {
	// 	logger.Debug("NO battery data available")
	// 	return
	// }
	// entities := make([]response.Entity, len(batteryPoints))
	// idx := 0

	// for deviceKey, points := range batteryPoints {
	// 	id, err := strconv.Atoi(deviceKey)
	// 	if err != nil {
	// 		logger.Debug("Conversion exception")
	// 	}
	// 	var entity response.Entity
	// 	for _, point := range points {
	// 		//设置id
	// 		entity.ID = id
	// 		//设置soc
	// 		if point.Name == "SOC" {
	// 			entity.SOC = int(point.Value)
	// 		}
	// 		//仓门指示灯
	// 		if point.Name == "cabinLight" {
	// 			entity.CabinLight = int(point.Value)
	// 		}
	// 		//电池是否锁定
	// 		param, err := global.GVA_PARAMS.GetParam(deviceKey)
	// 		if err != nil {
	// 			logger.Debug("Database query failure")
	// 		}
	// 		if param != nil {
	// 			entity.Lock = true
	// 		} else {
	// 			entity.Lock = false
	// 		}
	// 		//电池是否在线 0离线 1在线
	// 		if point.Name == "batteryInPlace" {
	// 			entity.Online = int(point.Value)
	// 		}
	// 		//电池电压 48 V 60V
	// 		if point.Name == "Capacity_V" {
	// 			if point.Value < 54 {
	// 				entity.Voltage = 48
	// 			} else {
	// 				entity.Voltage = 60
	// 			}
	// 		}
	// 	}
	// 	entities[idx] = entity
	// 	idx++
	// }
	// // 根据 ID 字段排序
	// sort.Slice(entities, func(i, j int) bool {
	// 	return entities[i].ID < entities[j].ID
	// })
	rand.Seed(time.Now().UnixNano()) // 设置随机数种子
	var entities []response.Entity
	for i := 1; i <= 15; i++ {
		entity := response.Entity{
			ID:         i,
			SOC:        rand.Intn(101),       // 0 到 100 的随机数
			CabinLight: rand.Intn(4),         // 0 到 3 的随机数
			Lock:       rand.Intn(2) == 0,    // true 或 false 随机
			Online:     rand.Intn(2),         // 0 或 1 的随机数
			Voltage:    48 + 12*rand.Intn(2), // 48 或 60 的随机数
		}
		entities = append(entities, entity)
	}
	response.OkWithData(entities, ctx)
}

// 获取编号以及数量信息
func (a *ReadApi) GetTheNumber(ctx *gin.Context) {
	//从缓存中获取数据
	modelsPtrs := global.GVA_STORE.All()
	groupData := groupData(modelsPtrs)
	var user model.User
	Number := &response.Number{}
	//编号
	Number.SerialNumber = global.GVA_CONFIG.Local.Number
	Number.FortyEight = 0
	Number.SixtyFour = 0
	//查询用户名root 的用户是否有address和电话
	error := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error
	if error != nil {
		logger.Debug("该换电柜没有设置用户名密码和地址")
	}
	Number.Address = user.Address
	Number.Phone = user.Phone
	//获取分组中电池数据
	batteryPoints, ok := groupData["battery"]
	if !ok {
		logger.Debug("NO battery data available")
		response.OkWithData(Number, ctx)
		return
	}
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
		logger.Debug("NO battery data available")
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
		logger.Debug("NO battery data available")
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
		logger.Debug("NO battery data available")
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
			case "Capacity_V":
				//电压
				if point.Value < 54 {
					table.Voltage = 48
				} else {
					table.Voltage = 60
				}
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
		logger.Debug("NO meterData data available")
		response.OkWithData("表计数据为null", ctx)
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
		logger.Debug("NO inverter data available")
		response.OkWithData("没有VTG", ctx)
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
		logger.Debug("NO inverter data available")
		response.OkWithData("电池数据为null", ctx)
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
	response.OkWithData(tables, ctx)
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
		logger.Debug("NO inverter data available")
		return
	}
	//等待1秒
	time.Sleep(1 * time.Second)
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
	if start.Start == 1 {
		//判断开启逆变的电池是否大于2
		if len(num) >= 2 {
			//使用异步开启
			go func() {
				//判断逆变器状态
				for {
					//逆变器检测
					inverter, ok := groupData["inverter"]
					if !ok {
						logger.Debug("NO inverter data available")
					} else {
						for _, v := range inverter {
							for _, point := range v {
								if point.Name == "SysState" {
									//判断是否在线
									if point.Value == 0 || point.Value == 1 {
										//判断是否开启主控逆变
										if point.Name == "12#RemoteOnOffControl" {
											if point.Value == 0 {
												//设置最大使能拉
												Write("3", "12#powerControlEnablePull", 1)
												//设置最大放电功率
												Write("3", "12#ActivePowerExportLimit", 100)
												//开启远程
												Write("3", "12#RemoteOnOffControl", 1)
												break
											}
										}
									}
								}
							}
						}
					}
				}
			}()
		} else {
			response.OkWithData("放电电池小于2个不能放电", ctx)
		}
	} else if start.Start == 0 {
		//如果逆变器为null  则直接关闭主控板 但是不能直接关闭单仓放电
		Write("0", "11#InverterSwitch", 0)
		for i := 1; i < 10; i++ {
			var mid string
			if i > 5 {
				mid = "1"
			} else {
				mid = "0"
			}
			//关闭单仓逆变
			Write(mid, string(rune(i))+"#SeriesConnection", 0)
		}
		response.OkWithData(start, ctx)
		//逆变器在线状态
		inverter, ok := groupData["inverter"]
		if !ok {
			logger.Info("逆变器数据为null")
		}
		for _, v := range inverter {
			for _, point := range v {
				if point.Name == "RemoteOnOffControl" {
					if point.Value == 1 {
						//关闭远程
						Write("3", "12#RemoteOnOffControl", 0)
						//如果主控不为为null 则有序关闭
						Write("0", "11#InverterSwitch", 0)
						for i := 1; i < 10; i++ {
							var mid string
							if i > 5 {
								mid = "1"
							} else {
								mid = "0"
							}
							//关闭单仓逆变
							Write(mid, string(rune(i))+"#SeriesConnection", 0)
						}
						response.OkWithData(start, ctx)
					}
				}
			}
		}
	}
	response.OkWithData("关闭失败条件不满足", ctx)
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
