-- 获取电池是否满足条件
local json = require('json')
local resp = require('resp')
local ctx = require('context')
local mainParms = json.decode(req.mainParms)
local bid = tonumber(mainParms.bid)
local number = tonumber(mainParms.number)
local soc = tonumber(mainParms.bid)
if bid == 0 then
    local socValues = {}
    for i = 1, number do
        local mid = math.floor((i - 1) / 5)
        local soc = ctx.getModel(tostring(mid)).points[tostring(i) .. '#SOC']
        if soc ~= nil and soc.value ~= nil then
            local lock = ctx.get(tostring(i))
            if lock ~= nil and not lock['has'] then
                local socData = {
                    id = 1,
                    mid = mid,
                    bid = i,
                    soc = soc.value
                }
                table.insert(socValues, socData)
            end
        end
    end
    table.sort(socValues, function(a, b)
        return a.soc < b.soc
    end)
    local maxSocValue = socValues[#socValues]
    if maxSocValue ~= nil then
        if maxSocValue.soc > soc then
            ctx.set(tostring(maxSocValue.bid), tostring(maxSocValue.bid) .. '#user')
            local response = {
                id = 1,
                mid = maxSocValue.mid,
                bid = maxSocValue.bid,
                soc = maxSocValue.soc,
                type = 'GETWAREHOUSEID'
            }
            return resp.okWithData(response)
        end
    end
else
    local mid = math.floor((bid - 1) / 5)
    local lock = ctx.get(tostring(bid))
    if lock ~= nil and not lock['has'] then
        ctx.set(tostring(bid), tostring(bid) .. '#user')
        local responses = {
            id = 1,
            mid = mid,
            bid = bid,
            type = 'GETWAREHOUSEID'
        }
        return resp.okWithData(responses)
    end
end
return resp.abort('No available battery')



-- --取电开门脚本
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local preResult = json.decode(req.preResult)
-- local model = ctx.getModel(preResult.mid .. '')
-- local bno = model.points[preResult.bid .. '#ID']
-- if bno ~= nil then
--     if bno.strValue ~= '' then
--         ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
--         return resp.okWithData({
--             id = 2,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             gbno = bno.strValue,
--             type =
--             'REMOVETHEBATTERYANDOPENTHEDOOR'
--         })
--     end
-- end
-- return resp.fail()


-- -- 判断电池在位情况
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(tostring(preResult.mid)).points[tostring(preResult.bid) .. '#batteryInPlace']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         return resp.okWithData({
--             id = 3,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             gbno = preResult.gbno,
--             type = 'REMOVETHEBATTERY'
--         })
--     end
-- end
-- return resp.fail()

-- -- 取电关门判断 {exp=0} 预期值
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         ctx.del(preResult.bid .. '')
--         return resp.okWithData({
--             id = 4,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             gbno = preResult.gbno,
--             type = 'REMOVETHEBATTERYANDCLOSETHEDOOR'
--         })
--     end
-- end
-- return resp.fail()







-- -- 获取电池是否满足条件
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local mainParms = json.decode(req.mainParms)
-- if mainParms.bid == 0 then
--     local socValues = {}
--     for i = 1, mainParms.number do
--         local mid = math.floor((i - 1) / 5)
--         local soc = ctx.getModel(tostring(mid)).points[tostring(i) .. '#SOC']
--         if soc ~= nil and soc.value ~= nil then
--             local lock = ctx.get(tostring(i))
--             if lock ~= nil and not lock['has'] then
--                 local socData = { id = 1, mid = mid, bid = i, soc = soc.value }
--                 table.insert(socValues, socData)
--             end
--         end
--     end
--     table.sort(socValues, function(a, b) return a.soc < b.soc end)
--     local maxSocValue = socValues[#socValues]
--     if maxSocValue ~= nil then
--         if maxSocValue.soc > mainParms.soc then
--             ctx.set(tostring(maxSocValue.bid), tostring(maxSocValue.bid) .. '#user')
--             local response = {
--                 id = 1,
--                 mid = maxSocValue.mid,
--                 bid = maxSocValue.bid,
--                 soc = maxSocValue.soc,
--                 type =
--                 'GETWAREHOUSEID'
--             }
--             return resp.okWithData(response)
--         end
--     end
-- else
--     local mid = math.floor((mainParms.bid - 1) / 5)
--     local lock = ctx.get(tostring(mainParms.bid))
--     if lock ~= nil and not lock['has'] then
--         ctx.set(tostring(mainParms.bid), tostring(mainParms.bid) .. '#user')
--         local responses = { id = 1, mid = mid, bid = mainParms.bid, type = 'GETWAREHOUSEID' }
--         return resp.okWithData(responses)
--     end
-- end
-- return resp.abort('No available battery')

-- --取电开门脚本
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local preResult = json.decode(req.preResult)
-- local model = ctx.getModel(preResult.mid .. '')
-- local bno = model.points[preResult.bid .. '#ID']
-- if bno ~= nil then
--     if bno.strValue ~= '' then
--         ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
--         return resp.okWithData({
--             id = 2,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             gbno = bno.strValue,
--             type =
--             'REMOVETHEBATTERYANDOPENTHEDOOR'
--         })
--     end
-- end
-- return resp.fail()

-- -- 判断电池在位情况
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(tostring(preResult.mid)).points[tostring(preResult.bid) .. '#batteryInPlace'] if gateState ~= nil then if gateState.value == curParms.exp then return resp.okWithData({ id = 3, mid = preResult.mid, bid = preResult.bid, gbno = preResult.gbno, type = 'REMOVETHEBATTERY' }) end end return resp.fail()

-- -- 取电关门判断 {exp=0} 预期值
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         return resp.okWithData({
--             id = 4,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             gbno = preResult.gbno,
--             type =
--             'REMOVETHEBATTERYANDCLOSETHEDOOR'
--         })
--     end
-- end
-- ctx.del(preResult.bid .. '')
-- return resp.okWithData({
--     id = 4,
--     mid = preResult.mid,
--     bid = preResult.bid,
--     gbno = preResult.gbno,
--     type =
--     'REMOVETHEBATTERYANDCLOSETHEDOOR'
-- })
