package vm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
	"trcb"
	"trcb/global"
	"trcb/logger"
	"trcb/model"

	lua "github.com/yuin/gopher-lua"
	"gorm.io/gorm"
)

const Request = "local resp = require(\"resp\") "

// lua 方法抽象
var ErrNoPayLoad = errors.New("no payload and path is nil")

type Fun struct {
	SignName string
	Des      string
	Payload  string
	Path     string
	// 入参 会传递给 lua脚本
	Params map[string]string
}
type H map[string]any

// 执行 回调 入参,出参
func (f *Fun) Do() (H, error) {
	l := lua.NewState()
	req := l.NewTable()
	defer l.Close()
	for key, value := range f.Params {
		req.RawSet(lua.LString(key), lua.LString(value))
	}
	// 传递 params 给fun
	l.SetGlobal("req", req)
	l.PreloadModule("context", Loader)

	var err error
	if f.Payload != "" {
		payload := global.LUA_PATH + Request + f.Payload
		err = l.DoString(payload)
	} else if f.Path != "" {
		err = l.DoFile(f.Path)
	}

	if err != nil {
		return nil, err
	} else {
		resp := &H{}
		err := json.Unmarshal([]byte(l.Get(-1).String()), &resp)
		if err != nil {
			return nil, err
		}
		return *resp, nil
	}
}
func (f *Fun) DoWithContext(ctx context.Context) (H, error) {
	l := lua.NewState()
	req := l.NewTable()
	defer l.Close()
	for key, value := range f.Params {
		req.RawSet(lua.LString(key), lua.LString(value))
	}
	l.SetContext(ctx)
	// 传递 params 给fun
	l.SetGlobal("req", req)
	l.PreloadModule("context", Loader)

	var err error
	if f.Payload != "" {
		payload := global.LUA_PATH + Request + f.Payload
		err = l.DoString(payload)
	} else if f.Path != "" {
		err = l.DoFile(f.Path)
	}

	if err != nil {
		return nil, err
	} else {
		resp := &H{}
		err := json.Unmarshal([]byte(l.Get(-1).String()), &resp)
		if err != nil {
			return nil, err
		}

		return *resp, nil
	}
}

func NewFun(Payload string, path string, params map[string]string) *Fun {
	return &Fun{Payload: Payload, Path: path, Params: params}
}

func Loader(L *lua.LState) int {
	// register functions to the table
	mod := L.SetFuncs(L.NewTable(), exports)
	// returns the module
	L.Push(mod)
	return 1
}

var exports = map[string]lua.LGFunction{
	"getGModel": getModeldev,
	"getModel":  getModel,
	// lua 脚本直接写入
	"write": write,
	// 堵塞检查值是否为预期值
	"check": check,
	// 堵塞检查是否不为预期值 不推荐 使用会打破脚本的原子性
	"checkNo": checkNot,
	//wait
	// 堵塞等待单位毫秒
	"wait": wait,
	"set":  set,
	"get":  get,
	"del":  del,
	// 不推荐使用 可能导致脚本的复杂度过高
	"publish": publish,
	//执行时间量任务时修改状态时使用
	"getBachAll":   getBachAll,
	"setBachBySeq": setBachBySeq,
	//新增修改边端用户名密码
	"userDB": UandIUserDb,
	//修改边端柜子安装地址和 运营商电话号码
	"update": Updateadd,
	//修改检查充电执行逻辑
	"checkBatter": CheckBatter,
	//获取设置表数据信息
	"getUser": getUser,

	//有序充电设置
	"OrderlyCharging": OrderlyCharging,
	"reset":           reset,
	//电池数据召测
	"getBatters": getBatters,
}

// 设置电池状态
func CheckBatter(L *lua.LState) int {
	// 获取参数
	status := lua.LVAsNumber(L.Get(1))
	// 查询用户名为root的用户是否存在
	var user model.User
	if err := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error; err != nil {
		logger.Info("Failed to find user with username 'root': ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}

	//对数据库进行更新
	if err := global.GVA_USER_DB.Model(&user).Update("check_status", status).Error; err != nil {
		// Handle the error
		logger.Info("Failed to update check_status: ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}
	// 构建返回的Lua表
	result := L.NewTable()
	result.RawSetString("status", lua.LString(status.String()))
	result.RawSetString("gid", lua.LString(global.GVA_CONFIG.Local.Number))
	// 推送返回的Lua表
	L.Push(result)
	return 1
}

// 获取设置表数据信息
func getUser(L *lua.LState) int {
	// 查询用户名为root的用户是否存在
	var user model.User
	if err := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error; err != nil {
		logger.Info("Failed to find user with username 'root': ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}
	result := L.NewTable()
	result.RawSetString("address", lua.LString(user.Address))
	result.RawSetString("phone", lua.LString(user.Phone))
	result.RawSetString("root", lua.LString(user.Username))
	result.RawSetString("password", lua.LString(user.Password))
	result.RawSetString("Check", lua.LNumber(user.CheckStatus))
	result.RawSetString("StartTs", lua.LNumber(user.StartTs))
	result.RawSetString("EndTs", lua.LNumber(user.EndTs))
	result.RawSetString("NoChargeTimes", lua.LString(user.NoChargeTimes))
	L.Push(result)
	return 1
}

func publish(L *lua.LState) int {
	topic := L.Get(1).String()
	qos := lua.LVAsNumber(L.Get(2))
	re := lua.LVAsBool(L.Get(3))
	content := L.Get(4)
	global.GVA_CLI.Publish(topic, byte(qos), re, content)
	return 0
}

// 插入有序充电
func OrderlyCharging(L *lua.LState) int {
	var user model.User
	//获取用户名
	name := L.Get(1).String()
	//StartTs 开始时间Day
	StartTs := lua.LVAsNumber(L.Get(2))
	//EndTs  结束时间Day
	EndTs := lua.LVAsNumber(L.Get(3))
	//NoChargeTimes 时间戳秒
	NoChargeTimes := L.Get(4).String()
	user.Username = name
	if err := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error; err != nil {
		L.Push(lua.LString("The user could not be found. The cabinet is not installed 'root': " + err.Error()))
		return 1
	}
	//开始day
	user.StartTs = int64(StartTs)
	//结束Day
	user.EndTs = int64(EndTs)
	//时间戳秒
	user.NoChargeTimes = NoChargeTimes
	if err := global.GVA_USER_DB.Updates(&user).Error; err != nil {
		// 处理更新密码时的错误
		L.Push(lua.LString("Orderly charge write failure>>>>" + err.Error()))
		return 1
	} else {
		L.Push(lua.LString("Orderly charging written successfully"))
		return 1
	}
}

// 修改登录用户名密码 电话号码
// func UandIUserDb(L *lua.LState) int {
// 	var user model.User
// 	phone := L.Get(1).String()
// 	name := L.Get(2).String()
// 	pwd := L.Get(3).String()
// 	tab := L.NewTable()
// 	error := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error
// 	if error != nil {
// 		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
// 		if err != nil {
// 			logger.Error("Failed to hash password: ", err)
// 			tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 			tab.RawSet(lua.LString("name"), lua.LString(name))
// 			tab.RawSet(lua.LString("password"), lua.LString(err.Error()))
// 			tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 			L.Push(tab)
// 		}
// 		//检查错误是否为GORM“未找到记录”错误
// 		if errors.Is(error, gorm.ErrRecordNotFound) {
// 			//新增一条
// 			newUser := model.User{
// 				Phone:    phone,
// 				Username: name,
// 				Password: string(hashedPassword),
// 			}
// 			//将新用户保存到数据库
// 			if err := global.GVA_USER_DB.Create(&newUser).Error; err != nil {
// 				logger.Info("Failed to create a new user: ", err)
// 				//处理创建新用户时的错误
// 				tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 				tab.RawSet(lua.LString("name"), lua.LString(name))
// 				tab.RawSet(lua.LString("password"), lua.LString(err.Error()))
// 				tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 				return 1
// 			} else {
// 				logger.Info("New user created successfully")
// 				// 处理成功创建新用户的情况
// 				tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 				tab.RawSet(lua.LString("name"), lua.LString(name))
// 				tab.RawSet(lua.LString("password"), lua.LString(hashedPassword))
// 				tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 				L.Push(tab)
// 				return 1
// 			}
// 		} else {
// 			logger.Info("Query failed: ", error)
// 			//处理其他类型的错误
// 			tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 			tab.RawSet(lua.LString("name"), lua.LString(name))
// 			tab.RawSet(lua.LString("password"), lua.LString(error.Error()))
// 			tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 			L.Push(tab)
// 			return 1
// 		}
// 	} else {
// 		logger.Info("找到用户，正在更新密码")
// 		//在更新新密码之前对其进行哈希处理
// 		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
// 		if err != nil {
// 			logger.Info("Failed to hash password: ", err.Error())
// 			//处理散列密码时的错误
// 			tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 			tab.RawSet(lua.LString("name"), lua.LString(name))
// 			tab.RawSet(lua.LString("password"), lua.LString(err.Error()))
// 			tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 			L.Push(tab)
// 			return 1
// 		}
// 		//在数据库中更新用户的密码
// 		if pwd != "" {
// 			user.Password = string(hashedPassword)
// 		}
// 		if phone != "" {
// 			user.Phone = string(phone)
// 		}
// 		if err := global.GVA_USER_DB.Save(&user).Error; err != nil {
// 			logger.Info("Failed to update user's password: ", err)
// 			// 处理更新密码时的错误
// 			tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 			tab.RawSet(lua.LString("name"), lua.LString(name))
// 			tab.RawSet(lua.LString("password"), lua.LString(err.Error()))
// 			tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 			L.Push(tab)
// 			return 1
// 		} else {
// 			logger.Info("User's password updated successfully")
// 			// 处理用户密码更新成功
// 			tab.RawSet(lua.LString("phone"), lua.LString(phone))
// 			tab.RawSet(lua.LString("name"), lua.LString(name))
// 			tab.RawSet(lua.LString("password"), lua.LString(hashedPassword))
// 			tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
// 			L.Push(tab)
// 			return 1
// 		}
// 	}
// }

func UandIUserDb(L *lua.LState) int {
	var user model.User
	phone := L.Get(1).String()
	name := L.Get(2).String()
	pwd := L.Get(3).String()
	tab := L.NewTable()
	isNotEmpty := func(s string) bool {
		return s != "" && s != "null" && s != "nil"
	}
	// 统一的错误处理函数
	handleError := func(err error) int {
		tab.RawSet(lua.LString("phone"), lua.LString(phone))
		tab.RawSet(lua.LString("name"), lua.LString(name))
		tab.RawSet(lua.LString("password"), lua.LString(err.Error()))
		tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
		L.Push(tab)
		return 1
	}
	// 查询用户
	error := global.GVA_USER_DB.Where("username = ?", name).First(&user).Error
	if error != nil {
		return handleError(error)
	}
	// if error != nil {
	// 	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	// 	if err != nil {
	// 		logger.Error("Failed to hash password: ", err)
	// 		return handleError(err)
	// 	}
	// 	if errors.Is(error, gorm.ErrRecordNotFound) {
	// 		// 新增用户
	// 		newUser := model.User{
	// 			Phone:    phone,
	// 			Username: name,
	// 			Password: string(hashedPassword),
	// 		}
	// 		if err := global.GVA_USER_DB.Create(&newUser).Error; err != nil {
	// 			logger.Info("Failed to create a new user: ", err)
	// 			return handleError(err)
	// 		}
	// 		logger.Info("New user created successfully")
	// 		tab.RawSet(lua.LString("password"), lua.LString(string(hashedPassword)))
	// 	} else {
	// 		logger.Info("Query failed: ", error)
	// 		return handleError(error)
	// 	}
	// } else {
	logger.Info("User found, updating password")
	if isNotEmpty(pwd) {
		user.Password = string(pwd)
		tab.RawSet(lua.LString("password"), lua.LString(pwd))
	}
	if isNotEmpty(phone) {
		logger.Info("传入值为:", phone)
		user.Phone = phone
	}
	if err := global.GVA_USER_DB.Save(&user).Error; err != nil {
		logger.Info("Failed to update user's password: ", err)
		return handleError(err)
	}
	logger.Info("User's password updated successfully")
	// }
	tab.RawSet(lua.LString("phone"), lua.LString(phone))
	tab.RawSet(lua.LString("name"), lua.LString(name))
	tab.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
	L.Push(tab)
	return 1
}

func Updateadd(L *lua.LState) int {
	// 获取参数
	address := L.Get(1).String()
	// 查询用户名为root的用户是否存在
	var user model.User
	if err := global.GVA_USER_DB.Where("username = ?", "root").First(&user).Error; err != nil {
		logger.Info("Failed to find user with username 'root': ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}
	// 构造更新的字段
	updateFields := make(map[string]interface{})
	if address != "" && address != "null" {
		updateFields["address"] = address
	}
	// 更新用户的地址和电话
	if err := global.GVA_USER_DB.Model(&user).Updates(updateFields).Error; err != nil {
		logger.Info("Failed to update address and phone: ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}
	// 构建返回的Lua表
	result := L.NewTable()
	result.RawSetString("address", lua.LString(address))
	result.RawSetString("gid", lua.LString(global.GVA_CONFIG.Local.Number))
	// 推送返回的Lua表
	L.Push(result)
	return 1
}

// 1 模型id
func getModel(L *lua.LState) int {
	key := L.Get(-1).String()
	model, ok := global.GVA_STORE.Get(key)
	if !ok {
		L.Push(L.NewTable())
	} else {
		tab := L.NewTable()
		tab.RawSet(lua.LString("name"), lua.LString(model.Name))
		tab.RawSet(lua.LString("id"), lua.LString(model.ID))
		tab.RawSet(lua.LString("device"), lua.LString(model.Device))
		arr := L.NewTable()
		for _, p := range model.Points {
			point := L.NewTable()
			point.RawSet(lua.LString("address"), lua.LString(p.Address))
			point.RawSet(lua.LString("name"), lua.LString(p.Name))
			point.RawSet(lua.LString("des"), lua.LString(p.Des))
			point.RawSet(lua.LString("value"), lua.LNumber(p.Value))
			point.RawSet(lua.LString("strValue"), lua.LString(p.StrValue))
			point.RawSet(lua.LString("type"), lua.LNumber(p.Type))
			point.RawSet(lua.LString("act"), lua.LNumber(p.Act))
			point.RawSet(lua.LString("rate"), lua.LNumber(p.Rate))
			arr.RawSet(lua.LString(p.ID), point)
		}
		tab.RawSet(lua.LString("points"), arr)
		L.Push(tab)
	}
	return 1
}

func getModeldev(L *lua.LState) int {
	key := L.Get(-1).String()
	model, ok := global.GVA_API.GetModel(key)
	if !ok {
		L.Push(L.NewTable())
	} else {
		tab := L.NewTable()
		tab.RawSet(lua.LString("name"), lua.LString(model.Name))
		tab.RawSet(lua.LString("id"), lua.LString(model.ID))
		tab.RawSet(lua.LString("device"), lua.LString(model.Device))
		arr := L.NewTable()
		for _, p := range model.Points {
			point := L.NewTable()
			point.RawSet(lua.LString("address"), lua.LString(p.Address))
			point.RawSet(lua.LString("name"), lua.LString(p.Name))
			point.RawSet(lua.LString("des"), lua.LString(p.Des))
			point.RawSet(lua.LString("value"), lua.LNumber(p.Value))
			point.RawSet(lua.LString("strValue"), lua.LString(p.StrValue))
			point.RawSet(lua.LString("type"), lua.LNumber(p.Type))
			point.RawSet(lua.LString("act"), lua.LNumber(p.Act))
			point.RawSet(lua.LString("rate"), lua.LNumber(p.Rate))
			arr.RawSet(lua.LString(p.ID), point)
		}
		tab.RawSet(lua.LString("points"), arr)
		L.Push(tab)
	}
	return 1
}

// 1 模型id
// 2 点位id
// 3 写入值
// 提高写入的级别
func write(L *lua.LState) int {
	mid := L.Get(1).String()
	pid := L.Get(2).String()
	value := lua.LVAsNumber(L.Get(3))
	if dm, ok := global.GVA_DMS.Get(mid); ok {
		resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: pid, Value: float64(value)}}})
		if err != nil {
			L.Push(lua.LNumber(2))
		}
		if len(resp.Points) == 0 {
			L.Push(lua.LNumber(2))
		}
		// 校验返回的值是否全部为成功 否则返回失败
		for _, p := range resp.Points {
			if p.StrValue != "ok" {
				L.Push(lua.LNumber(2))
			}
		}

	} else {
		L.Push(lua.LNumber(1))
	}
	L.Push(lua.LNumber(0))
	return 1
}

// 1 模型id
// 2 点位id
// 3 预期的值
// 4 采集间隔
// 5 超时时间 传入0 表示无限等待
func check(L *lua.LState) int {
	mid := L.Get(1).String()
	pid := L.Get(2).String()
	exp := lua.LVAsNumber(L.Get(3))
	intv := lua.LVAsNumber(L.Get(4))
	out := lua.LVAsNumber(L.Get(5))
	dead := time.Now().Add(time.Second * time.Duration(out))
	for {
		if out > 0 {
			if time.Now().After(dead) {
				L.Push(lua.LNumber(2))
				return 1
			}
		}

		time.Sleep(time.Duration(intv) * time.Millisecond)
		model, ok := global.GVA_STORE.Get(mid)
		if !ok {
			L.Push(lua.LNumber(1))
			return 1
		}
		for _, v := range model.Points {
			if v.ID == pid {
				if v.Value == float64(exp) {
					L.Push(lua.LNumber(0))
					return 1
				}
			}
		}
	}
}

// Not recommended
func checkNot(L *lua.LState) int {
	mid := L.Get(1).String()
	pid := L.Get(2).String()
	exp := lua.LVAsNumber(L.Get(3))
	intv := lua.LVAsNumber(L.Get(4))
	out := lua.LVAsNumber(L.Get(5))
	dead := time.Now().Add(time.Second * time.Duration(out))
	for {
		if out > 0 {
			if time.Now().After(dead) {
				L.Push(lua.LNumber(2))
				return 1
			}
		}

		time.Sleep(time.Duration(intv) * time.Millisecond)
		model, ok := global.GVA_STORE.Get(mid)
		if !ok {
			L.Push(lua.LNumber(1))
			return 1
		}
		for _, v := range model.Points {
			if v.ID == pid {
				if v.Value != float64(exp) {
					L.Push(lua.LNumber(0))
					return 1
				}
			}
		}
	}
}

// lua 脚本睡
// 入参 time int 单位毫秒
func wait(L *lua.LState) int {
	waitTime := lua.LVAsNumber(L.Get(-1))
	time.Sleep(time.Duration(waitTime) * time.Millisecond)
	return 0
}

func reset(L *lua.LState) int {
	global.Barriers.Reset()
	return 0
}

// ErrRecordNotFound   key value
func set(L *lua.LState) int {
	key := L.Get(1).String()
	value := L.Get(2).String()
	params := &model.Param{Key: key, Value: value}
	param, err := global.GVA_PARAMS.GetParam(key)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			err := global.GVA_PARAMS.Insert(params)
			if err != nil {
				L.Push(lua.LNumber(0))
			}
			return 1
		}
		if err != nil {
			L.Push(lua.LNumber(1))
		}
		return 1
	}
	param.Value = value
	err = global.GVA_PARAMS.UpdateParamById(param)

	if err != nil {
		L.Push(lua.LNumber(1))
		return 1
	}
	L.Push(lua.LNumber(0))
	return 1
}
func get(L *lua.LState) int {
	key := L.Get(1).String()
	tab := L.NewTable()
	param, err := global.GVA_PARAMS.GetParam(key)
	if err != nil {
		tab.RawSet(lua.LString("has"), lua.LFalse)
		L.Push(tab)
		return 1
	} else {
		tab.RawSet(lua.LString("has"), lua.LTrue)
		tab.RawSet(lua.LString("value"), lua.LString(param.Value))
		tab.RawSet(lua.LString("key"), lua.LString(param.Key))
	}
	L.Push(tab)
	return 1
}
func del(L *lua.LState) int {
	key := L.Get(1).String()
	err := global.GVA_PARAMS.DeleteParam(key)
	if err != nil {
		L.Push(lua.LNumber(1))
		return 1
	}
	L.Push(lua.LNumber(0))
	return 1
}

// 查询当前所有主分支
func getBachAll(L *lua.LState) int {
	tabAll := L.NewTable()
	arr := L.NewTable()
	for _, model := range global.GVA_BACH {
		tab := L.NewTable()
		tab.RawSet(lua.LString("id"), lua.LString(rune(model.ID)))
		tab.RawSet(lua.LString("seq"), lua.LString(model.Seq))
		tab.RawSet(lua.LString("parms"), lua.LString(model.Params))
		tab.RawSet(lua.LString("mod"), lua.LString(rune(model.Mod)))
		arr.RawSet(lua.LString(model.ID), tab)
	}
	tabAll.RawSet(lua.LString("mainBach"), tabAll)
	L.Push(tabAll)
	return 1
}

// 根据seq设置指定主任务是否开始执行
func setBachBySeq(L *lua.LState) int {
	seq := L.Get(1).String()
	value := lua.LVAsNumber(L.Get(2))
	global.GVA_DB.Model(&model.MainBranch{}).Where("seq=?", seq).Update("mod", value)
	return 1
}

// 召测电池数据
func getBatters(L *lua.LState) int {
	// 获取当前时间
	currentTime := time.Now()
	// 格式化时间
	time := currentTime.Format("2006-01-02 15:04:05")
	//指定召测仓室
	bid := L.Get(1).String()
	resp := cleaning(global.GVA_STORE.All())
	tabAll := L.NewTable()
	arr := L.NewTable()
	if bid != "0" {
		for _, v := range resp.Data {
			//召测指定仓室
			if v.ID == bid {
				for _, a := range v.Points {
					tab := L.NewTable()
					tab.RawSet(lua.LString("id"), lua.LString(rune(a.ID)))
					tab.RawSet(lua.LString("tData"), lua.LString(a.TData))
					tab.RawSet(lua.LString("name"), lua.LString(a.Name))
					tab.RawSet(lua.LString("type"), lua.LString(a.Type))
					tab.RawSet(lua.LString("strVal"), lua.LString(a.StrVal))
					tab.RawSet(lua.LString("val"), lua.LString(rune(a.Val)))
					arr.RawSet(lua.LString("points"), tab)
				}
				arr.RawSet(lua.LString("id"), lua.LString(v.ID))
				arr.RawSet(lua.LString("name"), lua.LString(v.Name))
				tabAll.RawSet(lua.LString("data"), arr)
			}
		}
		tabAll.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
		tabAll.RawSet(lua.LString("gtime"), lua.LString(time))
	} else {
		for _, v := range resp.Data {
			id, err := strconv.Atoi(v.ID)
			if err != nil {
				logger.Debug("Transformation failed")
			}
			//判断只有电池数据才给召测上报
			if id >= 1 && id <= 15 {
				for _, a := range v.Points {
					tab := L.NewTable()
					tab.RawSet(lua.LString("id"), lua.LString(rune(a.ID)))
					tab.RawSet(lua.LString("tData"), lua.LString(a.TData))
					tab.RawSet(lua.LString("name"), lua.LString(a.Name))
					tab.RawSet(lua.LString("type"), lua.LString(fmt.Sprint(a.Type)))
					tab.RawSet(lua.LString("strVal"), lua.LString(a.StrVal))
					tab.RawSet(lua.LString("val"), lua.LString(rune(a.Val)))
					arr.RawSet(lua.LString("points"), tab)
				}
				arr.RawSet(lua.LString("id"), lua.LString(v.ID))
				arr.RawSet(lua.LString("name"), lua.LString(v.Name))
				tabAll.RawSet(lua.LString("data"), arr)
			}
		}
		tabAll.RawSet(lua.LString("gid"), lua.LString(global.GVA_CONFIG.Local.Number))
		tabAll.RawSet(lua.LString("gtime"), lua.LString(time))
	}
	L.Push(tabAll)
	return 1
}

// 数据清洗
func cleaning(md []*trcb.Model) *model.Repost {
	gmap := groupData(md)
	result := cleanGroupedData(gmap)
	respt := model.Repost{
		Gid:   global.GVA_CONFIG.Local.Number,
		GTime: time.Now(),
		Data:  result,
	}
	return &respt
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

func cleanGroupedData(groupedData map[string]map[string][]trcb.Point) []model.DataAll {
	var result []model.DataAll
	for _, points := range groupedData {
		// 构建 Data 结构体
		for key, point := range points {
			// 构建 PArrys 切片
			var pArrys []model.PArrys
			num := 0
			for _, p := range point {
				pArrys = append(pArrys, model.PArrys{
					ID:     int16(num),
					TData:  p.Name,
					Type:   model.Type(p.Type),
					Name:   p.Des,
					StrVal: p.StrValue,
					Val:    p.Value,
				})
				num++
			}
			num = 0
			name := ""          // 默认为空
			if len(point) > 0 { // 检查数组是否为空
				name = point[0].Meta["g"]
			}
			result = append(result, model.DataAll{
				ID:     key,
				Name:   name,
				Points: pArrys,
			})
		}
	}
	return result
}
