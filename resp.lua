--
-- resp.lua
--
-- 脚本统一返回器
--
local resp = {_version = "0.1.2"}

local json = require("json")

function resp.ok()
    return json.encode({status = 0, msg = "ok"})
end

--- 返回成功
function resp.okWithData(args)
    local result = {status = 0, msg = "ok"}
    for k, v in pairs(args) do result[k] = v end
    return json.encode(result)
end

--- 返回成功
function resp.fail(msg)
    return json.encode({status = 7, msg = msg})
end
-- 强制结束
function resp.abort(msg)
    return json.encode({status = -100, msg = msg})
end

-- 指定步骤到 stage 步
function resp.go(stage)
    return json.encode({status = -200,stage = stage})
end

return resp
