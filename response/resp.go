package response

// 手动初始化响应
type ManualInitResp struct {
	// 0 成功 1部分成功  2 全部失败
	Status int `json:"status"`
	// 初始化成功的id
	ID []string `json:"id"`
}

// 驱动状态响应
type DevResp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State int32  `json:"state"`
}
type FunResponse struct {
	Code int            `json:"code"`
	Data map[string]any `json:"data"`
	Msg  string         `json:"msg"`
}

//换电柜响应状态(针对换电柜使用)
type Entity struct {
	//仓id
	ID int `json:"id"`
	//电池SOC
	SOC int `json:"soc"`
	//仓状态 仓门指示灯(0空仓不亮 1绿灯电量%80以上 2红灯第一80 3黄灯电池故障)
	CabinLight int `json:"cabinLight"`
	//是否锁定 true false
	Lock bool `json:"Lock"`
	//电池是否在线 0离线 1在线
	Online int `json:"online"`
	//电池电压 48 V 60V
	Voltage int `json:"voltage"`
}


//换电柜数量
type Number struct {
	//地址
	Address string
	//联系电话
	Phone string
	//柜编号
	SerialNumber string
	//48V 数量
	FortyEight int
	//64V 数量
	SixtyFour int
	//空仓数量
	NilNumber int
}

//登录返回token
type Token struct {
	//状态
	Code int `json:"code"`
	//用户名
	UserNme string `json:"userName"`
	//token
	Token string `json:"token"`
}

//换电柜检测
type CabinetDetection struct {
	//相电压
	AVg float64 `json:"aVg"`
	//电流
	AEc float64 `json:"aEc"`
	//功率
	APw float64 `json:"aPw"`
	//A相无功功率
	ARPw float64 `json:"arPw"`
	//总无功功率
	TalPw float64 `json:"talPw"`
	//正向有功总
	PaPg float64 `json:"paPg"`
	//反向有功总
	PaPt float64 `json:"paPt"`

	//温度
	TePt float64 `json:"tePt"`
	//烟感状态 0：正常  1：报警
	SoSmk float64 `json:"soSmk"`
	//倾斜传感 0：正常  1：报警
	Tsg float64 `json:"tsg"`
	//水侵传感  0：正常  1：报警
	Wis float64 `json:"wis"`
}

//仓室检测
type WarehouseInspection struct {
	ID int16 `json:"id"`
	//电压
	Voltage float64 `json:"voltage"`
	//电流
	ElectricCurrent float64 `json:"electricCurrent"`
	//功率
	Power float64 `json:"power"`
	//电池在位情况(1在位 0离线)
	BatteryInPlace float64 `json:"batteryInPlace"`
	//门锁状态(0闭合 1打开)
	GateState float64 `json:"gateState"`
	// 烟感状态 0：正常  1：报警
	SoSmk float64 `json:"soSmk"`
	//温度
	TePt float64 `json:"tePt"`
	//电池soc
	SOC float64 `json:"soc"`
	//电池充放电状态 1从电 2放电
	ChargingStart float64 `json:"chargingStart"`
	//仓状态 仓门指示灯(0空仓不亮 1绿灯电量%80以上 2红灯第一80 3黄灯电池故障 )
	CabinLight int `json:"cabinLight"`
}

//VTG检测
type VTGDetection struct {
	//表计检测
	//放电电压
	DischargeVoltage float64 `json:"dischargeVoltage"`
	//放电电流
	DischargeEC float64 `json:"dischargeEC"`
	//放电功率
	DischargePower float64 `json:"dischargePower"`
	//逆变器检测
	//电压
	ItVoltage float64 `json:"itVoltage"`
	//电流
	ItElectricCurrent float64 `json:"itElectricCurrent"`
	//功率
	ItPower float64 `json:"itPower"`
	//放电电量
	DischargeCapacity float64 `json:"dischargeCapacity"`
	//仓室检测
	WarehouseInspection []WarehouseInspection `json:"warehouseInspection"`
}

//开启VTG 
type VTGstr struct{
	//启停VTG 0 开启  1关闭
    Start int `json:"start"`
}
