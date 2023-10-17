--
-- resp.lua
--
-- 脚本统一返回器
--
local resp = {_version = "0.1.2"}

json = require("json")

function resp.ok()
    result = {status = 0, msg = "ok"}
    return json.encode(result)
end

--- 返回成功
function resp.okWithData(args)
    result = {status = 0, msg = "ok"}
    for k, v in pairs(args) do result[k] = v end
    return json.encode(result)
end

--- 返回成功
function resp.fail(msg)
    result = {status = 7, msg = msg}
    return json.encode(result)
end

return resp
