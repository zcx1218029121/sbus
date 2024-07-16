-- --换电判断 是否有可换电电池
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local curParms = json.decode(req.curParms)
-- local mainParms=json.decode(req.mainParms)
-- if mainParms.bid > 0 then
--     local mid = math.floor((mainParms.bid - 1) / 5)
--     local lock = ctx.get(tostring(mainParms.bid))
--     if not lock['has'] then
--         local cabinLight = ctx.getModel(tostring(mid)).points[tostring(mainParms.bid) .. '#cabinLight']
--         if cabinLight and cabinLight.value == 0 then
--             ctx.set(mainParms.bid .. '', mainParms.bid .. '#user')
--             local response = {
--                 id = 1,
--                 mid = mid,
--                 bid = mainParms.bid,
--                 cab = 0,
--                 type = 'HDNULLWAREHOUSEID'
--             }
--             return resp.okWithData(response)
--         end
--     else
--         return resp.abort('The cabin has been locked')
--     end
-- else
--     for i = 1, mainParms.number do
--         local mid = math.floor((i - 1) / 5)
--         local lock = ctx.get(tostring(i))
--         if not lock['has'] then
--             local cabinLight = ctx.getModel(tostring(mid)).points[tostring(i) .. '#cabinLight']
--             if cabinLight and cabinLight.value == 0 then
--                 ctx.set(i .. '', i .. '#user')
--                 local response = {
--                     id = 1,
--                     mid = mid,
--                     bid = i,
--                     cab = 0,
--                     type = 'HDNULLWAREHOUSEID'
--                 }
--                 return resp.okWithData(response)
--             end
--         end
--     end
-- end
-- return resp.abort('No empty cabin')

-- --开空仓门
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local preResult = json.decode(req.preResult)
-- ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
-- return resp.okWithData({
--     id = 2,
--     mid = preResult.mid,
--     bid = preResult.bid,
--     type = 'OPENTHEDOORWITHELECTRICITY'
-- })


-- -- 换电电池在位情况  (exp=1)  1在位  0 离线
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#batteryInPlace']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
--         if bno ~= nil then
--             if bno.strValue ~= nil and bno.strValue ~= '' then
--                 return resp.okWithData({
--                     id = 3,
--                     mid = preResult.mid,
--                     bid = preResult.bid,
--                     gbno = bno.strValue,
--                     type = 'INSERTTHEBATTERY'
--                 })
--             end
--         end
--     end
-- end
-- return resp.fail()

-- -- 电池检查是否与传入电池一致
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local model = ctx.getModel(preResult.mid .. '')
-- local bno = model.points[preResult.bid .. '#ID']
-- if bno ~= nil then
--     if bno.strValue ~= nil then
--         if bno.strValue == curParms.exp or preResult.gbno == curParms.exp then
--             preResult['gbno'] = bno.strValue
--             preResult['id'] = 4
--             return resp.okWithData(preResult)
--         else
--             local gateState = model.points[preResult.bid .. '#gateState']
--             if gateState ~= nil and gateState.value ~= nil then
--                 if gateState.value == 1 then
--                     ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
--                 end
--             end
--         end
--     end
-- end
-- return resp.fail()

-- --充电
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local mainParams = json.decode(req.mainParms)
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- ctx.write(tostring(preResult.mid), preResult.bid .. '#chargingStart', curParms.value)
-- bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'].strValue
-- preResult['id'] = 5
-- return resp.okWithData(preResult)


-- -- 检查插入电池是否关门
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState']
-- -- 判断电池是否为nil
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         ctx.wait(1000)
--         local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
--         if bno ~= nil then
--             if bno.strValue ~= nil then
--                 return resp.okWithData({
--                     id = 6,
--                     mid = preResult.mid,
--                     bid = preResult.bid,
--                     gbno = bno.strValue,
--                     type = 'INSERTTHEBATTERYANDCLOSETHEDOOR'
--                 })
--             end
--         else
--             -- 门关了未检测到电池重新开门
--             ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
--         end
--     end
-- end
-- return resp.fail()

-- --换电电池在位情况  (exp=1)  1在位  0 离线
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#batteryInPlace']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
--         if bno ~= nil then
--             if bno.strValue ~= nil and bno.strValue ~= '' then
--                 return resp.okWithData({
--                     id = 7,
--                     mid = preResult.mid,
--                     bid = preResult.bid,
--                     gbno = bno.strValue,
--                     type = 'INSERTTHEBATTERY'
--                 })
--             end
--         end
--     end
-- end
-- return resp.fail()

-- --重入
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         ctx.wait(1000)
--         local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
--         if bno ~= nil then
--             if bno.strValue ~= nil then
--                 if string.len(bno.strValue) ~= 0 then
--                     ctx.del(preResult.bid .. '')
--                     return resp.okWithData({
--                         id = 8,
--                         mid = preResult.mid,
--                         bid = preResult.bid,
--                         gbno = bno.strValue,
--                     })
--                 end
--             end
--         end
--         return json.encode({ status = -200, stage = 2 })
--     end
-- end
-- return resp.fail()

-- -- 取电电池
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local preResult = json.decode(req.preResult)
-- local mid = 0
-- local socValues = {}
-- for i = 1, 10, 1 do
--     if i > 5 then
--         mid = 1
--     else
--         mid = 0
--     end
--     local soc = ctx.getModel(tostring(mid)).points[tostring(i) .. '#SOC']
--     if soc ~= nil then
--         local lock = ctx.get(tostring(i))
--         if lock ~= nil and not lock['has'] and i ~= preResult.bid then
--             local socData = {
--                 id = 9,
--                 mid = mid,
--                 rbid = i,
--                 soc = soc.value
--             }
--             table.insert(socValues, socData)
--         end
--     end
-- end
-- table.sort(socValues, function(a, b)
--     return a.soc < b.soc
-- end)
-- local maxSocValue = socValues[#socValues]
-- if maxSocValue ~= nil then
--     if maxSocValue.soc > 50 then
--         ctx.set(tostring(maxSocValue.rbid), tostring(maxSocValue.rbid) .. '#user')
--         local response = {
--             id = 9,
--             mid = maxSocValue.mid,
--             rbid = maxSocValue.rbid,
--             soc = maxSocValue.soc,
--             type = 'HDWAREHOUSEID'
--         }
--         return resp.okWithData(response)
--     end
-- end
-- return resp.abort('No available battery')


-- -- 取电开门脚本
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local preResult = json.decode(req.preResult)
-- local model = ctx.getModel(preResult.mid .. '')
-- local bno = model.points[preResult.rbid .. '#ID']
-- if bno ~= nil then
--     -- 判断电池是否读到到电池编号
--     if bno.strValue ~= '' then
--         ctx.write(preResult.mid .. '', preResult.rbid .. '#openTheDoor', 1)
--         return resp.okWithData({
--             id = 10,
--             mid = preResult.mid,
--             rbid = preResult.rbid,
--             rbno = bno.strValue,
--             type = 'REMOVETHEBATTERYANDOPENTHEDOOR'
--         })
--     end
-- end
-- return resp.fail()


-- -- 取电电池在位情况  (exp=1)  1在位  0 离线
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local model = ctx.getModel(preResult.mid .. '')
-- if model ~= nil then
--     -- 判断该key是否存在，如果不存在则会出现报错，使用rawget函数解决问题
--     local gateState = rawget(model.points, preResult.rbid .. '#batteryInPlace')

--     if gateState ~= nil then
--         if gateState.value == curParms.exp then
--             return resp.okWithData({
--                 id = 11,
--                 mid = preResult.mid,
--                 rbid = preResult.rbid,
--                 rbno = preResult.rbno,
--                 type = 'REMOVETHEBATTERY'
--             })
--         end
--     end
-- end
-- return resp.fail()

-- -- 取电关门判断 {exp=0} 预期值
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(tostring(preResult.mid)).points[tostring(preResult.rbid) .. '#gateState']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         ctx.del(preResult.rbid .. '')
--         return resp.okWithData({
--             id = 12,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             rbid = preResult.rbid,
--             rbno = preResult.rbno,
--             type = 'REMOVETHEBATTERYANDCLOSETHEDOOR'
--         })
--     end
-- end
-- return resp.fail()





-- --换电判断 是否有可换电电池
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local mainParms = json.decode(req.mainParms)
-- local bid = tonumber(mainParms.bid)
-- local number = tonumber(mainParms.number)
-- if bid > 0 then
--     local mid = math.floor((bid - 1) / 5)
--     local lock = ctx.get(tostring(bid))
--     if not lock['has'] then
--         local cabinLight = ctx.getModel(tostring(mid)).points[tostring(bid) .. '#cabinLight']
--         if cabinLight and cabinLight.value == 0 then
--             ctx.set(bid .. '', bid .. '#user')
--             local response = { id = 1, mid = mid, bid = bid, cab = 0, type = 'HDNULLWAREHOUSEID' }
--             return resp.okWithData(response)
--         end
--     else
--         return resp.abort('The cabin has been locked')
--     end
-- else
--     for i = 1, number do
--         local mid = math.floor((i - 1) / 5)
--         local lock = ctx.get(tostring(i))
--         if not lock['has'] then
--             local cabinLight = ctx.getModel(tostring(mid)).points[tostring(i) .. '#cabinLight']
--             if cabinLight and cabinLight.value == 0 then
--                 ctx.set(i .. '', i .. '#user')
--                 local response = { id = 1, mid = mid, bid = i, cab = 0, type = 'HDNULLWAREHOUSEID' }
--                 return resp.okWithData(response)
--             end
--         end
--     end
-- end
-- return resp.abort('No empty cabin')

-- --开空仓门
-- local json = require('json') local resp = require('resp') local ctx = require('context') local preResult = json.decode(req.preResult) ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1) return resp.okWithData({ id = 2,mid = preResult.mid,bid = preResult.bid, type = 'OPENTHEDOORWITHELECTRICITY'})


-- -- 换电电池在位情况  (exp=1)  1在位  0 离线
-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#batteryInPlace']
-- if gateState ~= nil then if gateState.value == curParms.exp then
--         local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID']
--         if bno ~= nil then if bno.strValue ~= nil and bno.strValue ~= '' then return resp.okWithData({ id = 3, mid =
--                 preResult.mid, bid = preResult.bid, gbno = bno.strValue, type = 'INSERTTHEBATTERY' }) end end
--     end end
-- return resp.fail()


-- -- 电池检查是否与传入电池一致
-- local json = require('json') local resp = require('resp') local ctx = require('context') local preResult = json.decode(req.preResult) local mainParms = json.decode(req.mainParms) local model = ctx.getModel(preResult.mid .. '') local bno = model.points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil then if bno.strValue == mainParms.bno or preResult.gbno == mainParms.bno then preResult['gbno'] = bno.strValue preResult['id'] = 4 return resp.okWithData(preResult) else local gateState = model.points[preResult.bid .. '#gateState'] if gateState ~= nil and gateState.value ~= nil then if gateState.value == 1 then ctx.write( preResult.mid .. '', preResult.bid .. '#openTheDoor', 1) end end end end end return resp.fail()

-- --充电
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) ctx.write(tostring(preResult.mid), preResult.bid .. '#chargingStart', curParms.value) bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'].strValue return resp.okWithData(preResult)


-- -- 检查插入电池是否关门
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState'] if gateState ~= nil then if gateState.value == curParms.exp then ctx.wait(1000) local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil then return resp.okWithData({ id = 6, mid = preResult.mid, bid = preResult.bid, gbno = bno.strValue, type = 'INSERTTHEBATTERYANDCLOSETHEDOOR' }) end else ctx.write(preResult.mid .. '', preResult.bid .. '#openTheDoor', 1) end end end return resp.fail()

-- --换电电池在位情况  (exp=1)  1在位  0 离线
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#batteryInPlace'] if gateState ~= nil then if gateState.value == curParms.exp then local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil and bno.strValue ~= '' then return resp.okWithData({ id = 7, mid = preResult.mid, bid = preResult.bid, gbno = bno.strValue, type = 'INSERTTHEBATTERY' }) end end end end return resp.fail()

-- --重入
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#gateState'] if gateState ~= nil then  if gateState.value == curParms.exp then ctx.wait(1000) local bno = ctx.getModel(preResult.mid .. '').points[preResult.bid .. '#ID'] if bno ~= nil then if bno.strValue ~= nil then if string.len(bno.strValue) ~= 0 then ctx.del(preResult.bid .. '') return resp.okWithData({ id = 8, mid = preResult.mid,bid = preResult.bid, gbno = bno.strValue, }) end end end return json.encode({ status = -200, stage = 2 }) end end return resp.fail()

-- -- 取电电池
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms=json.decode(req.mainParms) local preResult = json.decode(req.preResult) local socValues = {} for i = 1, mainParms.number, 1 do local mid = math.floor((i - 1) / 5) local soc = ctx.getModel(tostring(mid)).points[tostring(i) .. '#SOC'] if soc ~= nil then local lock = ctx.get(tostring(i)) if lock ~= nil and not lock['has'] and i ~= preResult.bid then local socData = { id = 9, mid = mid, rbid = i,soc = soc.value} table.insert(socValues, socData)  end end end table.sort(socValues, function(a, b) return a.soc < b.soc end) local maxSocValue = socValues[#socValues] if maxSocValue ~= nil then if maxSocValue.soc > mainParms.soc then ctx.set(tostring(maxSocValue.rbid), tostring(maxSocValue.rbid) .. '#user')local response = { id = 9, mid = maxSocValue.mid, rbid = maxSocValue.rbid, soc = maxSocValue.soc, type = 'HDWAREHOUSEID' } return resp.okWithData(response) end end return resp.abort('No available battery')

-- -- 取电开门脚本
-- local json = require('json') local resp = require('resp') local ctx = require('context') local preResult = json.decode(req.preResult) local model = ctx.getModel(preResult.mid .. '') local bno = model.points[preResult.rbid .. '#ID'] if bno ~= nil then if bno.strValue ~= '' then ctx.write(preResult.mid .. '', preResult.rbid .. '#openTheDoor', 1) return resp.okWithData({id = 10, mid = preResult.mid, rbid = preResult.rbid, rbno = bno.strValue, type = 'REMOVETHEBATTERYANDOPENTHEDOOR' }) end end return resp.fail()

-- -- 取电电池在位情况  (exp=1)  1在位  0 离线
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local model = ctx.getModel(preResult.mid .. '') if model ~= nil then local gateState = rawget(model.points, preResult.rbid .. '#batteryInPlace') if gateState ~= nil then if gateState.value == curParms.exp then return resp.okWithData({ id = 11, mid = preResult.mid, rbid = preResult.rbid, rbno = preResult.rbno, type = 'REMOVETHEBATTERY' }) end end end return resp.fail()

-- -- 取电关门判断 {exp=0} 预期值
-- local json = require('json') local ctx = require('context') local resp = require('resp') local preResult = json.decode(req.preResult) local curParms = json.decode(req.curParms) local gateState = ctx.getModel(tostring(preResult.mid)).points[tostring(preResult.rbid) .. '#gateState'] if gateState ~= nil then if gateState.value == curParms.exp then ctx.del(preResult.rbid .. '') return resp.okWithData({ id = 12, mid = preResult.mid, bid = preResult.bid, rbid = preResult.rbid, rbno = preResult.rbno, type = 'REMOVETHEBATTERYANDCLOSETHEDOOR' }) end end return resp.fail()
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
                    id = 6,
                    mid = preResult.mid,
                    bid =
                        preResult.bid,
                    gbno = bno.strValue,
                    type = 'INSERTTHEBATTERYANDCLOSETHEDOOR'
                })
            end
        else
            ctx.write(
                preResult.mid .. '', preResult.bid .. '#openTheDoor', 1)
        end
    end
end
return resp.fail()

-- local json = require('json')
-- local ctx = require('context')
-- local resp = require('resp')
-- local preResult = json.decode(req.preResult)
-- local curParms = json.decode(req.curParms)
-- local gateState = ctx.getModel(tostring(preResult.mid)).points[tostring(preResult.rbid) .. '#gateState']
-- if gateState ~= nil then
--     if gateState.value == curParms.exp then
--         ctx.del(preResult.rbid .. '')
--         return resp.okWithData({
--             id = 12,
--             mid = preResult.mid,
--             bid = preResult.bid,
--             rbid = preResult.rbid,
--             rbno =
--                 preResult.rbno,
--             type = 'REMOVETHEBATTERYANDCLOSETHEDOOR'
--         })
--     end
-- end
-- return resp.okWithData({
--     id = 12,
--     mid = preResult.mid,
--     bid = preResult.bid,
--     rbid = preResult.rbid,
--     rbno =
--         preResult.rbno,
--     type = 'REMOVETHEBATTERYANDCLOSETHEDOOR'
-- })
