local json = require('json')
local resp = require('resp')
local ctx = require('context')
local mainParms=json.decode(req.mainParms)
local mid = math.floor((mainParms.bid - 1) / 5)
local lock = ctx.get(mainParms.bid .. '')
if (lock == nil) then
    return resp.fail()
end
-- 锁定才给开门
if lock and lock['has'] == true then
    ctx.write(mid .. '', mainParms.bid .. '#openTheDoor', 1)
end
return resp.okWithData('成功')
--开门
-- local json = require('json') local resp = require('resp') local ctx = require('context') local mainParms=json.decode(req.mainParms) local mid = math.floor((mainParms.bid - 1) / 5) local lock = ctx.get(mainParms.bid .. '') if (lock == nil) then return resp.fail() end if lock and lock['has'] == true then ctx.write(mid .. '', mainParms.bid .. '#openTheDoor', 1) end return resp.okWithData('成功')


-- --结束订单
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local curParms = json.decode(req.curParms)
-- -- 仓室解锁订单结束
-- ctx.del(curParms.bid .. '', curParms.bid .. '#user')
-- return resp.okWithData({id = 1, bid = curParms.bid, msg = 'Successful execution'})


-- -- 设置电池充电检查
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local curParms = json.decode(req.curParms)
-- if (curParms.type == 1) then
--     ctx.checkBatter(curParms.type)
-- else
--     ctx.checkBatter(0)
-- end
-- local guser = ctx.getUser()
-- return resp.okWithData(guser)


-- -- 获取电池锁
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local lockedRooms = {}
-- for i = 1, 10, 1 do
--     local lock = ctx.get(tostring(i))
--     if (lock ~= nil) then
--         local lok = {
--             id = 1,
--             lock = lock
--         }
--         table.insert(lockedRooms, lok)
--     else
--         return resp.fail()
--     end
-- end
-- local res = {
--     id = 1,
--     byts = lockedRooms,
--     type = 'GET_LOCK'
-- }
-- return resp.okWithData(res)


-- -- 设置锁
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local curParms = json.decode(req.curParms)
-- ctx.set(tostring(curParms.bid), curParms.bid .. '#lock')
-- local req = {
--     id = 1,
--     bid = curParms.bid,
--     type = 'SET_LOCK'
-- }
-- return resp.okWithData(req)

-- --解锁
-- local json = require('json')
-- local resp = require('resp')
-- local ctx = require('context')
-- local curParms = json.decode(req.curParms)
-- ctx.del(tostring(curParms.bid))
-- local req = {
--     id = 1,
--     bid = curParms.bid,
--     type = 'UN_LOCK'
-- }
-- return resp.okWithData(req)