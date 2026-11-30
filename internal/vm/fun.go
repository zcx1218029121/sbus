package vm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"trcb"
	"trcb/logger"
	"trcb/model"

	lua "github.com/yuin/gopher-lua"
)

type LogEntry struct {
	Level string    `json:"level"`
	Msg   string    `json:"msg"`
	Time  time.Time `json:"time"`
}

const Request = "local resp = require(\"resp\") local json = require(\"json\") local ctx = require(\"context\")  "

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
	// req.main：把 mainParms 解码成对象，脚本可以直接 req.main.cabinet
	if mp, ok := f.Params["mainParms"]; ok && mp != "" {
		var decoded any
		if json.Unmarshal([]byte(mp), &decoded) == nil {
			req.RawSetString("main", toLua(l, decoded))
		}
	}
	// 传递 params 给fun
	l.SetGlobal("req", req)
	l.PreloadModule("context", Loader)

	var err error
	if f.Payload != "" {
		payload := fmt.Sprintf("%s %s %s", host().LuaPath(), Request, f.Payload)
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

func (f *Fun) DoWithValues(value float64) (H, error) {
	l := lua.NewState()
	defer l.Close()
	l.SetGlobal("value", lua.LNumber(value))
	l.PreloadModule("context", Loader)

	var err error
	if f.Payload != "" {
		payload := fmt.Sprintf("%s %s %s", host().LuaPath(), Request, f.Payload)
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
		payload := host().LuaPath() + Request + f.Payload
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
	// 按任务名触发一次可编排的控制流程，入参是对象
	"runJob": runJob,
	// 立即上报：all 全量 / changed 变化
	"report": report,
	// 向指定通道上报（该通道的定时任务用）
	"reportApp": reportApp,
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
	// 按位与
	"ba": BitwiseAnd,
	//日志召测
	"LogCall": LogCall,
}

func BitwiseAnd(l *lua.LState) int {
	resuVal := l.CheckNumber(1)
	fixd := l.CheckNumber(2)
	result := (int64(resuVal) & int64(fixd))
	l.Push(lua.LNumber(result))
	return 1
}

// 设置电池状态
func CheckBatter(L *lua.LState) int {
	// 获取参数
	status := lua.LVAsNumber(L.Get(1))
	// 查询用户名为root的用户是否存在
	user, err := host().RootUser()
	if err != nil {
		logger.Info("Failed to find user with username 'root': ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}

	//对数据库进行更新
	if err := host().UpdateUserFields(user, map[string]interface{}{"check_status": status}); err != nil {
		// Handle the error
		logger.Info("Failed to update check_status: ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}
	// 构建返回的Lua表
	result := L.NewTable()
	result.RawSetString("status", lua.LString(status.String()))
	result.RawSetString("gid", lua.LString(host().DeviceID()))
	// 推送返回的Lua表
	L.Push(result)
	return 1
}

// 获取设置表数据信息
func getUser(L *lua.LState) int {
	// 查询用户名为root的用户是否存在
	user, err := host().RootUser()
	if err != nil {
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
	_ = host().Publish(topic, byte(qos), re, content)
	return 0
}

// 插入有序充电
func OrderlyCharging(L *lua.LState) int {
	// 历史脚本仍会传用户名，但原实现固定操作 root，这里保持行为不变
	_ = L.Get(1).String()
	//StartTs 开始时间Day
	StartTs := lua.LVAsNumber(L.Get(2))
	//EndTs  结束时间Day
	EndTs := lua.LVAsNumber(L.Get(3))
	//NoChargeTimes 时间戳秒
	NoChargeTimes := L.Get(4).String()
	user, err := host().RootUser()
	if err != nil {
		L.Push(lua.LString("The user could not be found. The cabinet is not installed 'root': " + err.Error()))
		return 1
	}
	//开始day
	user.StartTs = int64(StartTs)
	//结束Day
	user.EndTs = int64(EndTs)
	//时间戳秒
	user.NoChargeTimes = NoChargeTimes
	if err := host().UpdateUserStruct(user); err != nil {
		// 处理更新密码时的错误
		L.Push(lua.LString("Orderly charge write failure>>>>" + err.Error()))
		return 1
	} else {
		L.Push(lua.LString("Orderly charging written successfully"))
		return 1
	}
}
func UandIUserDb(L *lua.LState) int {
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
		tab.RawSet(lua.LString("gid"), lua.LString(host().DeviceID()))
		L.Push(tab)
		return 1
	}
	// 查询用户
	user, error := host().UserByName(name)
	if error != nil {
		return handleError(error)
	}

	logger.Info("User found, updating password")
	if isNotEmpty(pwd) {
		user.Password = string(pwd)
		tab.RawSet(lua.LString("password"), lua.LString(pwd))
	}
	if isNotEmpty(phone) {
		logger.Info("传入值为:", phone)
		user.Phone = phone
	}
	if err := host().SaveUser(user); err != nil {
		logger.Info("Failed to update user's password: ", err)
		return handleError(err)
	}
	logger.Info("User's password updated successfully")
	// }
	tab.RawSet(lua.LString("phone"), lua.LString(phone))
	tab.RawSet(lua.LString("name"), lua.LString(name))
	tab.RawSet(lua.LString("gid"), lua.LString(host().DeviceID()))
	L.Push(tab)
	return 1
}

func Updateadd(L *lua.LState) int {
	// 获取参数
	address := L.Get(1).String()
	// 查询用户名为root的用户是否存在
	user, err := host().RootUser()
	if err != nil {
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
	if err := host().UpdateUserFields(user, updateFields); err != nil {
		logger.Info("Failed to update address and phone: ", err)
		// 返回错误信息
		L.Push(lua.LString(err.Error()))
		return 1
	}
	// 构建返回的Lua表
	result := L.NewTable()
	result.RawSetString("address", lua.LString(address))
	result.RawSetString("gid", lua.LString(host().DeviceID()))
	// 推送返回的Lua表
	L.Push(result)
	return 1
}

// 1 模型id
func getModel(L *lua.LState) int {
	key := L.Get(-1).String()
	model, ok := host().Model(key)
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
	model, ok := host().UpstreamModel(key)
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
	if dm, ok := host().Device(mid); ok {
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
		model, ok := host().Model(mid)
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
		model, ok := host().Model(mid)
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
	host().ResetBarrier()
	return 0
}

// ErrRecordNotFound   key value
func set(L *lua.LState) int {
	key := L.Get(1).String()
	value := L.Get(2).String()
	params := &model.Param{Key: key, Value: value}
	param, err := host().Param(key)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			err := host().InsertParam(params)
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
	err = host().SaveParam(param)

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
	param, err := host().Param(key)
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
	err := host().DeleteParam(key)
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
	for _, model := range host().ActiveBranches() {
		tab := L.NewTable()
		tab.RawSet(lua.LString("id"), lua.LString(strconv.FormatUint(uint64(model.ID), 10)))
		tab.RawSet(lua.LString("seq"), lua.LString(model.Seq))
		tab.RawSet(lua.LString("parms"), lua.LString(model.Params))
		tab.RawSet(lua.LString("mod"), lua.LString(strconv.Itoa(model.Mod)))
		arr.RawSet(lua.LString(strconv.FormatUint(uint64(model.ID), 10)), tab)
	}
	tabAll.RawSet(lua.LString("mainBach"), tabAll)
	L.Push(tabAll)
	return 1
}

// 根据seq设置指定主任务是否开始执行
func setBachBySeq(L *lua.LState) int {
	seq := L.Get(1).String()
	value := lua.LVAsNumber(L.Get(2))
	_ = host().SetBranchMod(seq, int(value))
	return 1
}

// 召测 指定点位数据

// params  {}

func getBatters(L *lua.LState) int {
	// 获取当前时间
	currentTime := time.Now()
	// 格式化时间
	time := currentTime.Format("2006-01-02 15:04:05")
	//指定召测仓室
	bid := L.Get(1).String()
	resp := cleaning(host().AllModels())
	tabAll := L.NewTable()
	arr := L.NewTable()
	if bid != "0" {
		for _, v := range resp.Data {
			//召测指定仓室
			if v.ID == bid {
				for _, a := range v.Points {
					tab := L.NewTable()
					tab.RawSet(lua.LString("id"), lua.LString(strconv.Itoa(int(a.ID))))
					tab.RawSet(lua.LString("tData"), lua.LString(a.TData))
					tab.RawSet(lua.LString("name"), lua.LString(a.Name))
					tab.RawSet(lua.LString("type"), lua.LString(fmt.Sprint(a.Type)))
					tab.RawSet(lua.LString("strVal"), lua.LString(a.StrVal))
					tab.RawSet(lua.LString("val"), lua.LString(strconv.FormatFloat(a.Val, 'f', -1, 64)))
					arr.RawSet(lua.LString("points"), tab)
				}
				arr.RawSet(lua.LString("id"), lua.LString(v.ID))
				arr.RawSet(lua.LString("name"), lua.LString(v.Name))
				tabAll.RawSet(lua.LString("data"), arr)
			}
		}
		tabAll.RawSet(lua.LString("gid"), lua.LString(host().DeviceID()))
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
					tab.RawSet(lua.LString("id"), lua.LString(strconv.Itoa(int(a.ID))))
					tab.RawSet(lua.LString("tData"), lua.LString(a.TData))
					tab.RawSet(lua.LString("name"), lua.LString(a.Name))
					tab.RawSet(lua.LString("type"), lua.LString(fmt.Sprint(a.Type)))
					tab.RawSet(lua.LString("strVal"), lua.LString(a.StrVal))
					tab.RawSet(lua.LString("val"), lua.LString(strconv.FormatFloat(a.Val, 'f', -1, 64)))
					arr.RawSet(lua.LString("points"), tab)
				}
				arr.RawSet(lua.LString("id"), lua.LString(v.ID))
				arr.RawSet(lua.LString("name"), lua.LString(v.Name))
				tabAll.RawSet(lua.LString("data"), arr)
			}
		}
		tabAll.RawSet(lua.LString("gid"), lua.LString(host().DeviceID()))
		tabAll.RawSet(lua.LString("gtime"), lua.LString(time))
	}
	L.Push(tabAll)
	return 1
}

// 日志召测
func LogCall(L *lua.LState) int {
	startTimeStr := L.Get(1).String()
	endTimeStr := L.Get(2).String()
	// 自定义时间格式 yyyy-MM-dd HH:mm:ss
	const timeFormat = "2006-01-02 15:04:05"
	// 解析传入的开始和结束时间
	startTime, err := time.Parse(timeFormat, startTimeStr)
	if err != nil {
		L.Push(lua.LString("invalid start time format"))
		return 1
	}
	endTime, err := time.Parse(timeFormat, endTimeStr)
	if err != nil {
		L.Push(lua.LString("invalid end time format"))
		return 1
	}
	logFileName := fmt.Sprintf("./data/sbus.log.%s", startTime.Format("20060102"))
	// 打开日志文件
	file, err := os.Open(logFileName)
	if err != nil {
		L.Push(lua.LString(fmt.Sprintf("failed to open log file: %s", logFileName)))
		return 1
	}
	defer file.Close()
	var filteredLogs []LogEntry
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		var logEntry LogEntry
		err = json.Unmarshal([]byte(line), &logEntry)
		if err != nil {
			continue
		}
		if logEntry.Time.After(startTime) && logEntry.Time.Before(endTime) {
			filteredLogs = append(filteredLogs, logEntry)
		}
	}
	if err := scanner.Err(); err != nil {
		L.Push(lua.LString("error reading log file"))
		return 1
	}
	filteredLogsJSON, err := json.Marshal(filteredLogs)
	if err != nil {
		L.Push(lua.LString("failed to marshal filtered logs"))
		return 1
	}
	// 返回过滤后的日志作为 Lua 字符串
	L.Push(lua.LString(string(filteredLogsJSON)))
	return 1
}

// 数据清洗
func cleaning(md []*trcb.Model) *model.Repost {
	gmap := groupData(md)
	result := cleanGroupedData(gmap)
	respt := model.Repost{
		Gid:   host().DeviceID(),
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

// runJob 触发一个已定义的任务。
//
//	ctx.runJob("夜间巡检", { cabinet = 3, reason = "远端遥调" })
//
// 返回本次执行的 Seq；失败返回 nil + 错误信息（脚本可据此决定是否 abort）。
//
// 这样协议适配脚本只负责"把帧翻译成一次控制意图"，
// 真正的控制序列留在任务定义里，改流程不用动协议脚本。
func runJob(L *lua.LState) int {
	name := L.CheckString(1)

	params := map[string]any{}
	if L.GetTop() >= 2 {
		if t, ok := L.Get(2).(*lua.LTable); ok {
			t.ForEach(func(k, v lua.LValue) {
				params[k.String()] = fromLua(v)
			})
		}
	}

	seq, err := host().RunJob(name, params)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LString(seq))
	return 1
}

// report 立即执行一次上报。
//
//	ctx.report("all")                   全量
//	ctx.report("all", "battery")        指定模型
//	ctx.report("changed")               只报有变化的点
//
// 定时上报由任务驱动：任务里放一步 report，间隔就是上报间隔。
// 这样上报节奏与其他业务动作走同一套调度，不再有独立的循环。
func report(L *lua.LState) int {
	mode := strings.ToLower(strings.TrimSpace(L.OptString(1, "all")))
	if mode == "" {
		mode = "all"
	}
	if mode != "all" && mode != "changed" {
		L.Push(lua.LNil)
		L.Push(lua.LString("report: mode 只能是 all 或 changed"))
		return 2
	}

	var models []string
	if L.GetTop() >= 2 && L.Get(2).Type() == lua.LTString {
		models = append(models, L.Get(2).String())
	}

	if err := host().Report(mode, models); err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LTrue)
	return 1
}

// reportApp 向指定通道上报一次。
//
//	ctx.reportApp("platform")
//
// 每条通道的定时任务就是一步这个：间隔 + 通道的捞取脚本 = 该 app 的上报行为。
func reportApp(L *lua.LState) int {
	name := L.CheckString(1)
	if err := host().ReportApp(name); err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LTrue)
	return 1
}
