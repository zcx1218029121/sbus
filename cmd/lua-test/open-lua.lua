-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local mainParms=json.decode(req.mainParms)
-- local mid = math.floor((mainParms.bid - 1) / 5)
-- local lock = ctx.get(mainParms.bid .. '')
-- if (lock == nil) then
--     return resp.fail()
-- end
-- -- 锁定才给开门
-- if lock and lock['has'] == true then
--     ctx.write(mid .. '', mainParms.bid .. '#openTheDoor', 1)
-- end
-- return resp.okWithData('成功')
--开门
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local mainParms = json.decode(req.mainParms)
-- local bid = tonumber(mainParms.bid)
-- local mid = math.floor((bid - 1) / 5)
-- local lock = ctx.get(bid .. '')
-- if (lock == nil) then
--     return resp.abort()
-- end
-- if lock and lock['has'] == true then
--     ctx.write(mid .. '', bid .. '#openTheDoor', 1)
-- end
-- return resp.ok()


-- --结束订单
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms = json.decode(req.mainParms) local bid=tonumber(mainParms.bid)ctx.del(bid .. '', bid .. '#user') return resp.okWithData({ id = 1, bid =bid, msg = 'Successful execution' })


-- -- 设置电池充电检查
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms=json.decode(req.mainParms) if (mainParms.type == 1) then ctx.checkBatter(mainParms.type) else ctx.checkBatter(0) end local guser = ctx.getUser() return resp.okWithData(guser)


-- -- 获取电池锁
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local mainParms = json.decode(req.mainParms)
-- local lockedRooms = {}
-- for i = 1, mainParms.number, 1 do
--     local lock = ctx.get(tostring(i))
--     if (lock ~= nil) then
--         local lok = { id = 1, lock = lock }
--         table.insert(lockedRooms, lok)
--     else return resp.fail() end
-- end
-- local res = { id = 1, byts = lockedRooms, type = 'GET_LOCK' }
-- return resp.okWithData(res)


-- -- 设置锁
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms = json.decode(req.mainParms) local bid=tonumber(mainParms.bid) ctx.set(tostring(bid), bid .. '#lock') local req = { id = 1, bid = bid, type = 'SET_LOCK' } return resp.okWithData(req)

-- --解锁
local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms = json.decode(req.mainParms) ctx.del(tostring(mainParms.bid)) local req = { id = 1, bid = mainParms.bid, type = 'UN_LOCK' } return resp.okWithData(req)

-- 设置边设备参数
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms = json.decode(req.mainParms) local sue = ctx.userDB(mainParms.phone, mainParms.userName, mainParms.password) if sue ~= nil then local response = { code = 200, phone = mainParms.phone, name = mainParms.userName, pwd = sue.password, gid = sue.gid, msg ='更新密码成功' } return resp.okWithData(response) end local response = { code = 500, msg = '更新密码失败' } return resp.okWithData(response)


-- 直接开门脚本
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms = json.decode(req.mainParms) local bid= tonumber(mainParms.bid) local mid = math.floor((bid - 1) / 5) ctx.write(mid .. '', bid .. '#openTheDoor', 1) ctx.wait(1000) local state = ctx.getModel(mid .. '').points[bid .. '#gateState'] if state ~= nil then local vals = { mid = mid, bid = bid, value = state.value, type = 'OPEN_THE_DOOR_DIRECTLY' } return resp.okWithData(vals) else local vals = {  mid = mid,  bid = bid,  type = 'OPEN_THE_DOOR_ERROR' } return resp.okWithData(vals) end


-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local mainParms = json.decode(req.mainParms)
-- local sue = ctx.update(mainParms.address)
-- if sue ~= nil then
--     local response = { gid = sue.gid, msg = '写入成功' }
--     return resp.okWithData(response)
-- end
-- return resp.okWithData({ code = 500 })
