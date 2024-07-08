-- 判断是否有空仓
local json = require('json')
local resp = require('resp')
local ctx = require('context')
local curParms = json.decode(req.curParms)
local modelId = 0
if curParms.bid > 0 then
    modelId = curParms.bid > 5 and 1 or 0
    local lock = ctx.get(tostring(curParms.bid))
    if lock ~= nil and not lock['has'] then
        local cabinLight = ctx.getModel(tostring(modelId)).points[tostring(curParms.bid) .. '#cabinLight']
        if cabinLight and cabinLight.value == 0 then
            ctx.set(curParms.bid .. '', curParms.bid .. '#user')
            local response = {
                id = 1,
                mid = modelId,
                bid = curParms.bid,
                cab = 0,
                type = 'RETURNWAREHOUSEID'
            }
            return resp.okWithData(response)
        end
    else
        return resp.abort('The cabin has been locked')
    end
else
    for i = 1, 10, 1 do
        modelId = i > 5 and 1 or 0
        local lock = ctx.get(tostring(i))
        if lock ~= nil and not lock['has'] then
            local cabinLight = ctx.getModel(tostring(modelId)).points[tostring(i) .. '#cabinLight']
            if cabinLight and cabinLight.value == 0 then
                ctx.set(i .. '', i .. '#user')
                local response = {
                    id = 1,
                    mid = modelId,
                    bid = i,
                    cab = 0,
                    type = 'RETURNWAREHOUSEID'
                }
                return resp.okWithData(response)
            end
        end
    end
end
return resp.abort('No empty cabin')

-- 开空仓门
local json = require('json')
local resp = require('resp')
local ctx = require('context')
local preResult = json.decode(req.preResult)
ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
local response = {
    id = 2,
    mid = preResult.mid,
    bid = preResult.bid,
    type = 'OPENTHEDOORWITHELECTRICITY'
}
return resp.okWithData(response)

-- 退电电池在位情况  (exp=1)  1在位  0 离线
local json = require('json')
local ctx = require('context')
local resp = require('resp')
local preResult = json.decode(req.preResult)
local curParms = json.decode(req.curParms)
local model = ctx.getModel(preResult.mid .. '')
if model ~= nil then
    local gateState = rawget(model.points, preResult.bid .. '#batteryInPlace')
    -- 表示key存在
    if gateState ~= nil and gateState.value ~= nil then
        if gateState.value == curParms.exp then
            local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
            if bno ~= nil then
                if bno.strValue ~= nil and bno.strValue ~= '' then
                    local response = {
                        id = 3,
                        mid = preResult.mid,
                        bid = preResult.bid,
                        gbno = bno.strValue,
                        type = 'INSERTTHEBATTERY'
                    }
                    return resp.okWithData(response)
                end
            end
        end
    end
end
return resp.fail()

-- 电池检查是否与传入电池一致
local json = require('json')
local resp = require('resp')
local ctx = require('context')
local preResult = json.decode(req.preResult)
local curParms = json.decode(req.curParms)
local model = ctx.getModel(preResult.mid .. '')
local bno = model.points[preResult.bid .. '#ID']
if bno ~= nil then
    if bno.strValue ~= '' then
        if bno.strValue == curParms.exp then
            preResult['id'] = 4
            preResult['gbno'] = bno.strValue
            return resp.okWithData(preResult)
        else
            ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
        end
    end
end
return resp.fail()

--放入电池是否满足预期值
local json = require('json')
local ctx = require('context')
local resp = require('resp')
local preResult = json.decode(req.preResult)
local curParms = json.decode(req.curParms)
local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState']
if gateState ~= nil then
    if gateState.value == curParms.exp then
        ctx.wait(1000)
        local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
        if bno ~= nil then
            if bno.strValue ~= nil then
                return resp.okWithData({
                    id = 5,
                    mid = preResult.mid,
                    bid = preResult.bid,
                    gbno = preResult.gbno,
                    type = 'INSERTTHEBATTERYANDCLOSETHEDOOR'
                })
            end
        else
            -- 门关了未检测到电池重新开门
            ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
        end
    end
end
return resp.fail()

-- 退电电池在位情况  (exp=1)  1在位  0 离线
local json = require('json')
local ctx = require('context')
local resp = require('resp')
local preResult = json.decode(req.preResult)
local curParms = json.decode(req.curParms)
local model = ctx.getModel(preResult.mid .. '')
if model ~= nil then
    local gateState = rawget(model.points, preResult.bid .. '#batteryInPlace')
    -- 判断 key 是否存在并且值不为 nil
    if gateState ~= nil and gateState.value ~= nil then
        if gateState.value == curParms.exp then
            local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
            if bno ~= nil then
                if bno.strValue ~= nil and bno.strValue ~= '' then
                    return resp.okWithData({
                        id = 6,
                        mid = preResult.mid,
                        bid = preResult.bid,
                        gbno = bno.strValue,
                        type = 'INSERTTHEBATTERY'
                    })
                end
            end
        end
    end
end
return resp.fail()

-- 电池在位状态 再次检查 避免通过快速拔插电池 绕过归还检查
-- 需要注意 为了兼容未升级的版本 resp.go(stage) 方法要用原始类型替换
-- 在未升级的程序版本中 resp.go(stage) 会退化成 resp.fail()
-- 并不会导致 意外的情况出现
local json = require('json')
local ctx = require('context')
local resp = require('resp')
local preResult = json.decode(req.preResult)
local curParms = json.decode(req.curParms)
local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState']
if gateState ~= nil then
    if gateState.value == curParms.exp then
        ctx.wait(1000)
        local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
        if bno ~= nil then
            if bno.strValue ~= nil then
                if string.len(bno.strValue) ~= 0 then
                    return resp.okWithData({
                        id = 7,
                        mid = preResult.mid,
                        bid = preResult.bid,
                        gbno = bno.strValue,
                    })
                end
            end
        end
        return json.encode({ status = -200, stage = 2 })
    end
end
return resp.fail()

-- 退电成功自动开始充电充电
local json = require('json')
local ctx = require('context')
local resp = require('resp')
local mainParams = json.decode(req.mainParms)
local preResult = json.decode(req.preResult)
local curParms = json.decode(req.curParms)
ctx.del(preResult.bid .. '')
ctx.write(tostring(preResult.mid), preResult.bid .. '#chargingStart', curParms.value)
preResult['id'] = 8
return resp.okWithData(preResult)



-- 判断是否有空仓
local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms=json.decode(req.mainParms) if mainParms.bid > 0 then  local mid = math.floor((mainParms.bid - 1) / 5) local lock = ctx.get(tostring(curParms.bid)) if lock ~= nil and not lock['has'] then local cabinLight = ctx.getModel(tostring(mid)).points[tostring(mainParms.bid) .. '#cabinLight'] if cabinLight and cabinLight.value == 0 then ctx.set(mainParms.bid .. '', mainParms.bid .. '#user') local response = { id = 1, mid = mid, bid = mainParms.bid, cab = 0, type = 'RETURNWAREHOUSEID' } return resp.okWithData(response) end  else  return resp.abort('The cabin has been locked') end else for i = 1, mainParms.number, 1 do local mid = math.floor((i - 1) / 5) local lock = ctx.get(tostring(i))  if lock ~= nil and not lock['has'] then local cabinLight = ctx.getModel(tostring(mid)).points[tostring(i) .. '#cabinLight'] if cabinLight and cabinLight.value == 0 then ctx.set(i .. '', i .. '#user') local response = { id = 1, mid = mid,bid = i,cab = 0,type = 'RETURNWAREHOUSEID' } return resp.okWithData(response) end end end end return resp.abort('No empty cabin')

-- 开空仓门
local json = require('json') local resp = require('resp') local ctx = require('context') local preResult = json.decode(req.preResult) ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1) local response = { id = 2, mid = preResult.mid, bid = preResult.bid, type = 'OPENTHEDOORWITHELECTRICITY' } return resp.okWithData(response)

-- 退电电池在位情况  (exp=1)  1在位  0 离线
local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local model = ctx.getModel(preResult.mid .. '') if model ~= nil then  local gateState = rawget(model.points, preResult.bid .. '#batteryInPlace') if gateState ~= nil and gateState.value ~= nil then if gateState.value == curParms.exp then local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil and bno.strValue ~= '' then local response = { id = 3, mid = preResult.mid,  bid = preResult.bid, gbno = bno.strValue, type = 'INSERTTHEBATTERY' } return resp.okWithData(response) end end end end end return resp.fail()

-- 电池检查是否与传入电池一致
local json = require('json') local resp = require('resp') local ctx = require('context') local preResult = json.decode(req.preResult) local mainParms=json.decode(req.mainParms) local model = ctx.getModel(preResult.mid .. '') local bno = model.points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= '' then if bno.strValue == mainParms.exp then preResult['id'] = 4 preResult['gbno'] = bno.strValue return resp.okWithData(preResult) else ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1) end end end return resp.fail()

--放入电池是否满足预期值
local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState'] if gateState ~= nil then if gateState.value == curParms.exp then ctx.wait(1000) local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil then return resp.okWithData({  id = 5, mid = preResult.mid,  bid = preResult.bid,  gbno = preResult.gbno,  type = 'INSERTTHEBATTERYANDCLOSETHEDOOR' }) end  else  ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1) end end end return resp.fail()

-- 退电电池在位情况  (exp=1)  1在位  0 离线
local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local model = ctx.getModel(preResult.mid .. '') if model ~= nil then local gateState = rawget(model.points, preResult.bid .. '#batteryInPlace') if gateState ~= nil and gateState.value ~= nil then  if gateState.value == curParms.exp then local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil and bno.strValue ~= '' then return resp.okWithData({ id = 6, mid = preResult.mid,  bid = preResult.bid, gbno = bno.strValue, type = 'INSERTTHEBATTERY' }) end end end end end return resp.fail()



-- 电池在位状态 再次检查 避免通过快速拔插电池 绕过归还检查
-- 需要注意 为了兼容未升级的版本 resp.go(stage) 方法要用原始类型替换
-- 在未升级的程序版本中 resp.go(stage) 会退化成 resp.fail()
-- 并不会导致 意外的情况出现
local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState'] if gateState ~= nil then if gateState.value == curParms.exp then ctx.wait(1000) local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil then if string.len(bno.strValue) ~= 0 then return resp.okWithData({ id = 7, mid = preResult.mid, bid = preResult.bid,  gbno = bno.strValue, }) end end end return json.encode({ status = -200, stage = 2 }) end end return resp.fail()


-- 退电成功自动开始充电充电
local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) ctx.del(preResult.bid .. '') ctx.write(tostring(preResult.mid), preResult.bid .. '#chargingStart', curParms.value) preResult['id'] = 8 return resp.okWithData(preResult)